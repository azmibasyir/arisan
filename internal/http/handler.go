package http

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"my-notes-arisan/internal/model"
	"my-notes-arisan/internal/service"
	"my-notes-arisan/internal/store"
)

// Server merakit handler HTTP arisan.
type Server struct {
	svc    *service.ArisanService
	secret string
}

func NewServer(svc *service.ArisanService, secret string) *Server {
	return &Server{svc: svc, secret: secret}
}

// maxBodyBytes membatasi payload JSON.
const maxBodyBytes = 1 << 20 // 1 MiB

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// Routes mirrors the /api/arisan/* contract of the current my-notes API.
func (s *Server) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api/arisan", func(r chi.Router) {
		r.Use(s.internalAuth)
		r.Use(limitBody)
		r.Get("/", s.list)
		r.Post("/", s.create)
		r.Get("/{id}", s.get)
		r.Delete("/{id}", s.deleteGroup)
		r.Put("/{id}/settings", s.updateSettings)
		r.Post("/{id}/participants", s.addParticipant)
		r.Delete("/{id}/participants/{participantID}", s.removeParticipant)
		r.Post("/{id}/draw", s.draw)
		r.Post("/{id}/draws/latest/reset", s.resetLatestDraw)
		r.Post("/{id}/reset", s.resetCycle)
	})
	return r
}

// internalAuth: wajib X-Internal-Auth cocok + X-User-Id valid. Hanya SvelteKit
// proxy yang boleh (session sudah diverifikasi ke Rust API).
func (s *Server) internalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Internal-Auth")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.secret)) != 1 {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthenticated")
			return
		}
		uid := strings.TrimSpace(r.Header.Get("X-User-Id"))
		if uid == "" || len(uid) > 64 {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "X-User-Id tidak valid")
			return
		}
		ctx := context.WithValue(r.Context(), userIDKey{}, uid)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type userIDKey struct{}

func userID(r *http.Request) string {
	v, _ := r.Context().Value(userIDKey{}).(string)
	return v
}

// --- handlers ---

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	groups, err := s.svc.List(userID(r))
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, model.ArisanList{Groups: groups})
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var in service.CreateInput
	if err := decodeJSON(w, r, &in, false); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "payload tidak valid")
		return
	}
	g, err := s.svc.Create(userID(r), in)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	state, err := s.svc.Get(userID(r), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Delete(userID(r), chi.URLParam(r, "id")); err != nil {
		writeServiceErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in service.SettingsInput
	if err := decodeJSON(w, r, &in, false); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "payload tidak valid")
		return
	}
	g, err := s.svc.UpdateSettings(userID(r), chi.URLParam(r, "id"), in)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) addParticipant(w http.ResponseWriter, r *http.Request) {
	var in service.ParticipantInput
	if err := decodeJSON(w, r, &in, false); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "payload tidak valid")
		return
	}
	p, err := s.svc.AddParticipant(userID(r), chi.URLParam(r, "id"), in)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) removeParticipant(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.RemoveParticipant(userID(r), chi.URLParam(r, "id"), chi.URLParam(r, "participantID")); err != nil {
		writeServiceErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) draw(w http.ResponseWriter, r *http.Request) {
	res, err := s.svc.Draw(userID(r), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) resetLatestDraw(w http.ResponseWriter, r *http.Request) {
	state, err := s.svc.ResetLatestDraw(userID(r), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) resetCycle(w http.ResponseWriter, r *http.Request) {
	state, err := s.svc.ResetCycle(userID(r), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// --- helpers ---

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, required bool) error {
	if r.Body == nil {
		if required {
			return errors.New("empty body")
		}
		return nil
	}
	dec := json.NewDecoder(r.Body)
	err := dec.Decode(dst)
	if err != nil {
		if errors.Is(err, io.EOF) {
			if required {
				return err
			}
			return nil
		}
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func writeServiceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrValidation):
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", validationMessage(err))
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Arisan tidak ditemukan.")
	default:
		writeError(w, http.StatusInternalServerError, "INTERNAL", "terjadi kesalahan pada server")
	}
}

func validationMessage(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, ": "); i >= 0 {
		return msg[i+2:]
	}
	return msg
}
