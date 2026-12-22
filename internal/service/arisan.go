package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"my-notes-arisan/internal/model"
	"my-notes-arisan/internal/store"
)

const (
	MaxNameChars            = 80
	MaxParticipantNameChars = 60
	MaxParticipants         = 50
	MaxAmount               = 1_000_000_000
	MinRaceSeconds          = 5
	MaxRaceSeconds          = 120
)

var cadences = []string{"weekly", "biweekly", "monthly"}

// ErrValidation menandakan input tidak valid (→ 400).
var ErrValidation = errors.New("validation")

// ArisanService berisi aturan bisnis arisan (tanpa HTTP).
type ArisanService struct {
	store *store.ArisanStore
	now   func() time.Time
}

func NewArisanService(st *store.ArisanStore) *ArisanService {
	return &ArisanService{store: st, now: func() time.Time { return time.Now().UTC() }}
}

// nowFn untuk pengujian deterministik.
func (s *ArisanService) SetNow(fn func() time.Time) { s.now = fn }

func iso(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func validation(msg string) error { return fmt.Errorf("%w: %s", ErrValidation, msg) }

// Input types (JSON camelCase, same as current my-notes API).

type CreateInput struct {
	Name *string `json:"name"`
}

type SettingsInput struct {
	Name                 *string `json:"name"`
	Amount               *int64  `json:"amount"`
	Cadence              *string `json:"cadence"`
	NextDrawAt           *string `json:"nextDrawAt"`
	RaceDurationSeconds  *int64  `json:"raceDurationSeconds"`
}

type ParticipantInput struct {
	Name string `json:"name"`
}

// List returns the user's groups.
func (s *ArisanService) List(userID string) ([]model.ArisanGroup, error) {
	return s.store.ListByUser(userID)
}

// Get returns group + participants + draws.
func (s *ArisanService) Get(userID, id string) (model.ArisanState, error) {
	return s.loadState(id, userID)
}

// Create makes a new group with defaults.
func (s *ArisanService) Create(userID string, in CreateInput) (model.ArisanGroup, error) {
	name := ""
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if name == "" {
		name = "Arisan"
	}
	if len([]rune(name)) > MaxNameChars {
		return model.ArisanGroup{}, validation(fmt.Sprintf("Nama arisan harus 1–%d karakter.", MaxNameChars))
	}
	now := s.now()
	g := model.ArisanGroup{
		ID:                  uuid.NewString(),
		UserID:              userID,
		Name:                name,
		Amount:              0,
		Cadence:             "weekly",
		NextDrawAt:          iso(now.Add(7 * 24 * time.Hour)),
		Cycle:               1,
		RaceDurationSeconds: 30,
		CreatedAt:           iso(now),
		UpdatedAt:           iso(now),
	}
	if err := s.store.InsertGroup(g); err != nil {
		return model.ArisanGroup{}, err
	}
	return s.store.GetGroup(userID, g.ID)
}

// UpdateSettings merges partial settings into the group.
func (s *ArisanService) UpdateSettings(userID, id string, in SettingsInput) (model.ArisanGroup, error) {
	cur, err := s.store.GetGroup(userID, id)
	if err != nil {
		return model.ArisanGroup{}, err
	}

	name := cur.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if name == "" || len([]rune(name)) > MaxNameChars {
		return model.ArisanGroup{}, validation(fmt.Sprintf("Nama arisan harus 1–%d karakter.", MaxNameChars))
	}

	amount := cur.Amount
	if in.Amount != nil {
		amount = *in.Amount
	}
	if amount < 0 || amount > MaxAmount {
		return model.ArisanGroup{}, validation("Nominal setoran tidak valid.")
	}

	cadence := cur.Cadence
	if in.Cadence != nil {
		cadence = strings.ToLower(strings.TrimSpace(*in.Cadence))
	}
	if !contains(cadences, cadence) {
		return model.ArisanGroup{}, validation("Jadwal undian harus weekly, biweekly, atau monthly.")
	}

	nextDrawAt := cur.NextDrawAt
	if in.NextDrawAt != nil {
		parsed, err := parseRFC3339UTC(*in.NextDrawAt)
		if err != nil {
			return model.ArisanGroup{}, validation("Tanggal undian tidak valid.")
		}
		nextDrawAt = parsed
	}

	race := cur.RaceDurationSeconds
	if in.RaceDurationSeconds != nil {
		race = *in.RaceDurationSeconds
	}
	if race < MinRaceSeconds || race > MaxRaceSeconds {
		return model.ArisanGroup{}, validation(fmt.Sprintf("Durasi animasi harus %d–%d detik.", MinRaceSeconds, MaxRaceSeconds))
	}

	if err := s.store.UpdateSettings(userID, id, name, amount, cadence, nextDrawAt, race, iso(s.now())); err != nil {
		return model.ArisanGroup{}, err
	}
	return s.store.GetGroup(userID, id)
}

// Delete removes the group + children.
func (s *ArisanService) Delete(userID, id string) error {
	return s.store.DeleteGroup(userID, id)
}

// AddParticipant validates and inserts a participant.
func (s *ArisanService) AddParticipant(userID, groupID string, in ParticipantInput) (model.Participant, error) {
	if _, err := s.store.GetGroup(userID, groupID); err != nil {
		return model.Participant{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > MaxParticipantNameChars {
		return model.Participant{}, validation(fmt.Sprintf("Nama peserta harus 1–%d karakter.", MaxParticipantNameChars))
	}
	total, err := s.store.CountParticipants(groupID)
	if err != nil {
		return model.Participant{}, err
	}
	if total >= MaxParticipants {
		return model.Participant{}, validation(fmt.Sprintf("Maksimal %d peserta per arisan.", MaxParticipants))
	}
	dup, err := s.store.HasParticipantName(groupID, name)
	if err != nil {
		return model.Participant{}, err
	}
	if dup {
		return model.Participant{}, validation("Nama peserta itu sudah ada.")
	}
	p := model.Participant{
		ID:        uuid.NewString(),
		Name:      name,
		CreatedAt: iso(s.now()),
	}
	if err := s.store.InsertParticipant(p, groupID); err != nil {
		return model.Participant{}, err
	}
	return p, nil
}

// RemoveParticipant deletes a participant (idempotent).
func (s *ArisanService) RemoveParticipant(userID, groupID, participantID string) error {
	if _, err := s.store.GetGroup(userID, groupID); err != nil {
		return err
	}
	return s.store.DeleteParticipant(groupID, participantID)
}

// Draw performs the draw if due and at least two participants exist.
func (s *ArisanService) Draw(userID, id string) (model.DrawResult, error) {
	group, err := s.store.GetGroup(userID, id)
	if err != nil {
		return model.DrawResult{}, err
	}
	now := s.now()
	nowISO := iso(now)

	if group.NextDrawAt > nowISO {
		return model.DrawResult{}, validation("Undian berikutnya belum jatuh tempo.")
	}

	total, err := s.store.CountParticipants(id)
	if err != nil {
		return model.DrawResult{}, err
	}
	if total < 2 {
		return model.DrawResult{}, validation("Minimal 2 peserta untuk mengundi.")
	}

	nextDrawAt, err := NextDrawAfter(group.NextDrawAt, group.Cadence, now)
	if err != nil {
		return model.DrawResult{}, err
	}

	drawID := uuid.NewString()
	winner, err := s.store.DrawTx(userID, id, nowISO, drawID, nextDrawAt, group.Cycle, group.NextDrawAt)
	if errors.Is(err, store.ErrNoEligible) {
		return model.DrawResult{}, validation("Semua peserta sudah pernah menang. Mulai putaran baru.")
	}
	if err != nil {
		return model.DrawResult{}, err
	}

	state, err := s.loadState(id, userID)
	if err != nil {
		return model.DrawResult{}, err
	}

	return model.DrawResult{
		Winner:       winner,
		Draw:         model.Draw{ID: drawID, ParticipantID: winner.ID, ParticipantName: winner.Name, DrawnAt: nowISO, Cycle: group.Cycle},
		Group:        state.Group,
		Participants: state.Participants,
		Draws:        state.Draws,
	}, nil
}

// ResetLatestDraw undoes the latest draw in the current cycle.
func (s *ArisanService) ResetLatestDraw(userID, id string) (model.ArisanState, error) {
	group, err := s.store.GetGroup(userID, id)
	if err != nil {
		return model.ArisanState{}, err
	}
	drawID, participantID, drawnAt, prevNext, err := s.store.LatestDrawInCycle(id, group.Cycle)
	if errors.Is(err, store.ErrNotFound) {
		return model.ArisanState{}, validation("Belum ada undian di putaran ini.")
	}
	if err != nil {
		return model.ArisanState{}, err
	}
	// Draws created before prev_next_draw_at existed fall back to their draw
	// time, which is already due, so the winner can be drawn again immediately.
	nextDrawAt := drawnAt
	if prevNext != nil && *prevNext != "" {
		nextDrawAt = *prevNext
	}
	if err := s.store.ResetLatestDrawTx(userID, id, drawID, participantID, nextDrawAt, iso(s.now())); err != nil {
		return model.ArisanState{}, err
	}
	return s.loadState(id, userID)
}

// ResetCycle clears winner flags and bumps the cycle, keeping history.
func (s *ArisanService) ResetCycle(userID, id string) (model.ArisanState, error) {
	if _, err := s.store.GetGroup(userID, id); err != nil {
		return model.ArisanState{}, err
	}
	if err := s.store.ResetCycleTx(userID, id, iso(s.now())); err != nil {
		return model.ArisanState{}, err
	}
	return s.loadState(id, userID)
}

func (s *ArisanService) loadState(groupID, userID string) (model.ArisanState, error) {
	group, err := s.store.GetGroup(userID, groupID)
	if err != nil {
		return model.ArisanState{}, err
	}
	participants, err := s.store.ListParticipants(groupID)
	if err != nil {
		return model.ArisanState{}, err
	}
	draws, err := s.store.ListDraws(groupID)
	if err != nil {
		return model.ArisanState{}, err
	}
	return model.ArisanState{Group: group, Participants: participants, Draws: draws}, nil
}

// NextDrawAfter returns the first scheduled date after now, anchored to the
// original date (repeated from the anchor so monthly month-end dates do not
// drift: Jan 31 -> Feb 28 -> Mar 31).
func NextDrawAfter(from, cadence string, now time.Time) (string, error) {
	base, err := time.Parse(time.RFC3339, from)
	if err != nil {
		return "", err
	}
	base = base.UTC()
	for step := 1; step <= 10_000; step++ {
		candidate, err := addSteps(base, cadence, step)
		if err != nil {
			return "", err
		}
		if candidate.After(now) {
			return iso(candidate), nil
		}
	}
	return "", errors.New("arisan schedule overflow")
}

func addSteps(base time.Time, cadence string, steps int) (time.Time, error) {
	switch cadence {
	case "weekly":
		return base.AddDate(0, 0, 7*steps), nil
	case "biweekly":
		return base.AddDate(0, 0, 14*steps), nil
	case "monthly":
		// Preserve day-of-month with month-end clamping like chrono's checked_add_months.
		y, m, d := base.Date()
		month := int(m) - 1 + steps
		year := y + month/12
		month = month%12 + 1
		// clamp day to the last day of the target month
		last := daysInMonth(year, time.Month(month))
		if d > last {
			d = last
		}
		return time.Date(year, time.Month(month), d, base.Hour(), base.Minute(), base.Second(), base.Nanosecond(), time.UTC), nil
	default:
		return time.Time{}, fmt.Errorf("unknown arisan cadence %s", cadence)
	}
}

func daysInMonth(year int, month time.Month) int {
	// Day 0 of the next month is the last day of this month.
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func parseRFC3339UTC(raw string) (string, error) {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	return iso(t.UTC()), nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
