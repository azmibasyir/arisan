package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"my-notes-arisan/internal/service"
	"my-notes-arisan/internal/store"
)

const testSecret = "test-secret"

func testServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "arisan.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc := service.NewArisanService(store.NewArisanStore(db))
	return NewServer(svc, testSecret), dir
}

func do(t *testing.T, h http.Handler, method, path, user string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		req.Header.Set("X-Internal-Auth", testSecret)
		req.Header.Set("X-User-Id", user)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func decode(t *testing.T, rr *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode %q: %v", rr.Body.String(), err)
	}
	return m
}

func TestInternalAuthRequired(t *testing.T) {
	srv, _ := testServer(t)
	routes := srv.Routes()

	if rr := do(t, routes, "GET", "/api/arisan", "", ""); rr.Code != 401 {
		t.Fatalf("no auth: got %d", rr.Code)
	}
	req := httptest.NewRequest("GET", "/api/arisan", nil)
	req.Header.Set("X-Internal-Auth", "wrong")
	req.Header.Set("X-User-Id", "u1")
	rr := httptest.NewRecorder()
	routes.ServeHTTP(rr, req)
	if rr.Code != 401 {
		t.Fatalf("wrong secret: got %d", rr.Code)
	}
}

func TestGroupDrawAndResetScopedToOwner(t *testing.T) {
	srv, _ := testServer(t)
	routes := srv.Routes()
	owner, member := "owner-uuid", "member-uuid"

	created := do(t, routes, "POST", "/api/arisan", owner, `{"name":"Arisan Kantor"}`)
	if created.Code != 201 {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	groupID := decode(t, created)["id"].(string)

	for _, name := range []string{"Budi", "Siti"} {
		rr := do(t, routes, "POST", "/api/arisan/"+groupID+"/participants", owner, `{"name":"`+name+`"}`)
		if rr.Code != 201 {
			t.Fatalf("add %s: %d %s", name, rr.Code, rr.Body.String())
		}
	}

	past := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	settings := do(t, routes, "PUT", "/api/arisan/"+groupID+"/settings", owner,
		`{"name":"Arisan Kantor","amount":100000,"cadence":"weekly","nextDrawAt":"`+past+`","raceDurationSeconds":5}`)
	if settings.Code != 200 {
		t.Fatalf("settings: %d %s", settings.Code, settings.Body.String())
	}
	if got := decode(t, settings)["participantCount"].(float64); got != 2 {
		t.Fatalf("participantCount: %v", got)
	}

	// Other account cannot see the group.
	cross := do(t, routes, "GET", "/api/arisan/"+groupID, member, "")
	if cross.Code != 404 {
		t.Fatalf("cross-account: %d", cross.Code)
	}

	draw := do(t, routes, "POST", "/api/arisan/"+groupID+"/draw", owner, "")
	if draw.Code != 200 {
		t.Fatalf("draw: %d %s", draw.Code, draw.Body.String())
	}
	body := decode(t, draw)
	winner := body["winner"].(map[string]any)["name"].(string)
	if winner != "Budi" && winner != "Siti" {
		t.Fatalf("winner: %s", winner)
	}
	if len(body["draws"].([]any)) != 1 {
		t.Fatalf("draws: %v", body["draws"])
	}
	if body["group"].(map[string]any)["winnerCount"].(float64) != 1 {
		t.Fatalf("winnerCount: %v", body["group"])
	}

	reset := do(t, routes, "POST", "/api/arisan/"+groupID+"/draws/latest/reset", owner, "")
	if reset.Code != 200 {
		t.Fatalf("reset: %d %s", reset.Code, reset.Body.String())
	}
	resetBody := decode(t, reset)
	if len(resetBody["draws"].([]any)) != 0 {
		t.Fatalf("draws after reset: %v", resetBody["draws"])
	}
	if resetBody["group"].(map[string]any)["winnerCount"].(float64) != 0 {
		t.Fatalf("winnerCount after reset: %v", resetBody["group"])
	}
	for _, p := range resetBody["participants"].([]any) {
		if p.(map[string]any)["wonAt"] != nil {
			t.Fatalf("wonAt not cleared: %v", p)
		}
	}
}

func TestDrawNotDueAndValidation(t *testing.T) {
	srv, _ := testServer(t)
	routes := srv.Routes()
	owner := "u1"

	created := do(t, routes, "POST", "/api/arisan", owner, `{"name":""}`)
	if created.Code != 201 {
		t.Fatalf("create default name: %d", created.Code)
	}
	group := decode(t, created)
	if group["name"].(string) != "Arisan" {
		t.Fatalf("default name: %v", group["name"])
	}
	groupID := group["id"].(string)

	// Draw before due and with fewer than 2 participants.
	if rr := do(t, routes, "POST", "/api/arisan/"+groupID+"/draw", owner, ""); rr.Code != 400 {
		t.Fatalf("draw not due: %d", rr.Code)
	}
	if rr := do(t, routes, "POST", "/api/arisan/"+groupID+"/participants", owner, `{"name":"  "}`); rr.Code != 400 {
		t.Fatalf("blank participant: %d", rr.Code)
	}
	if rr := do(t, routes, "POST", "/api/arisan/"+groupID+"/participants", owner, `{"name":"Budi"}`); rr.Code != 201 {
		t.Fatalf("add Budi: %d", rr.Code)
	}
	if rr := do(t, routes, "POST", "/api/arisan/"+groupID+"/participants", owner, `{"name":"budi"}`); rr.Code != 400 {
		t.Fatalf("duplicate name: %d", rr.Code)
	}
	if rr := do(t, routes, "PUT", "/api/arisan/"+groupID+"/settings", owner, `{"cadence":"daily"}`); rr.Code != 400 {
		t.Fatalf("bad cadence: %d", rr.Code)
	}
}

func TestDeleteRemovesChildren(t *testing.T) {
	srv, _ := testServer(t)
	routes := srv.Routes()
	owner := "u1"

	groupID := decode(t, do(t, routes, "POST", "/api/arisan", owner, `{"name":"A"}`))["id"].(string)
	do(t, routes, "POST", "/api/arisan/"+groupID+"/participants", owner, `{"name":"Budi"}`)
	if rr := do(t, routes, "DELETE", "/api/arisan/"+groupID, owner, ""); rr.Code != 204 {
		t.Fatalf("delete: %d", rr.Code)
	}
	if rr := do(t, routes, "GET", "/api/arisan/"+groupID, owner, ""); rr.Code != 404 {
		t.Fatalf("get after delete: %d", rr.Code)
	}
}

// Ensure the router matches the full contract path shapes (no trailing slash
// surprises) like the SvelteKit proxy forwards them.
func TestRoutesMatchContract(t *testing.T) {
	srv, _ := testServer(t)
	routes := srv.Routes()
	owner := "u1"

	_ = chi.NewRouter
	for _, c := range []struct {
		method, path string
		code         int
	}{
		{"GET", "/api/arisan", 200},
		{"POST", "/api/arisan", 201},
	} {
		if rr := do(t, routes, c.method, c.path, owner, `{"name":"X"}`); rr.Code != c.code {
			t.Fatalf("%s %s: got %d want %d", c.method, c.path, rr.Code, c.code)
		}
	}
}

var _ = os.Getenv // keep imports tidy if unused in future edits
