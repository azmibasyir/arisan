package store

import (
	"database/sql"
	"errors"
	"strings"

	"my-notes-arisan/internal/model"
)

// ArisanStore menyimpan arisan groups, participants, dan draws di SQLite.
type ArisanStore struct {
	db *sql.DB
}

func NewArisanStore(db *sql.DB) *ArisanStore {
	return &ArisanStore{db: db}
}

// groupSelect menghitung participantCount/winnerCount per group.
const groupSelect = `SELECT g.id, g.user_id, g.name, g.amount, g.cadence, g.next_draw_at,
        g.cycle, g.race_duration_seconds, g.created_at, g.updated_at,
        (SELECT COUNT(*) FROM arisan_participants p WHERE p.group_id = g.id) AS participant_count,
        (SELECT COUNT(*) FROM arisan_participants p WHERE p.group_id = g.id AND p.won_at IS NOT NULL) AS winner_count
     FROM arisan_groups g`

type scanner interface {
	Scan(dest ...any) error
}

func scanGroup(row scanner) (model.ArisanGroup, error) {
	var g model.ArisanGroup
	err := row.Scan(&g.ID, &g.UserID, &g.Name, &g.Amount, &g.Cadence, &g.NextDrawAt,
		&g.Cycle, &g.RaceDurationSeconds, &g.CreatedAt, &g.UpdatedAt,
		&g.ParticipantCount, &g.WinnerCount)
	return g, err
}

// ListByUser mengembalikan semua grup milik user, urut created_at ASC.
func (s *ArisanStore) ListByUser(userID string) ([]model.ArisanGroup, error) {
	rows, err := s.db.Query(groupSelect+" WHERE g.user_id = ? ORDER BY g.created_at ASC", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := make([]model.ArisanGroup, 0)
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

// GetGroup mengembalikan grup milik user, atau ErrNotFound.
func (s *ArisanStore) GetGroup(userID, id string) (model.ArisanGroup, error) {
	row := s.db.QueryRow(groupSelect+" WHERE g.id = ? AND g.user_id = ?", id, userID)
	g, err := scanGroup(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ArisanGroup{}, ErrNotFound
	}
	return g, err
}

// InsertGroup membuat grup baru dengan default weekly/amount 0/cycle 1.
func (s *ArisanStore) InsertGroup(g model.ArisanGroup) error {
	_, err := s.db.Exec(`INSERT INTO arisan_groups
		(id, user_id, name, amount, cadence, next_draw_at, cycle, race_duration_seconds, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ID, g.UserID, g.Name, g.Amount, g.Cadence, g.NextDrawAt, g.Cycle,
		g.RaceDurationSeconds, g.CreatedAt, g.UpdatedAt)
	return err
}

// UpdateSettings menyimpan perubahan settings; mengembalikan ErrNotFound bila
// grup bukan milik user.
func (s *ArisanStore) UpdateSettings(userID, id, name string, amount int64, cadence, nextDrawAt string, raceDurationSeconds int64, updatedAt string) error {
	res, err := s.db.Exec(`UPDATE arisan_groups
		SET name = ?, amount = ?, cadence = ?, next_draw_at = ?,
		    race_duration_seconds = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`,
		name, amount, cadence, nextDrawAt, raceDurationSeconds, updatedAt, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteGroup menghapus grup beserta peserta dan riwayat undiannya.
func (s *ArisanStore) DeleteGroup(userID, id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM arisan_participants WHERE group_id = ?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM arisan_draws WHERE group_id = ?", id); err != nil {
		return err
	}
	res, err := tx.Exec("DELETE FROM arisan_groups WHERE id = ? AND user_id = ?", id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// ListParticipants mengembalikan peserta grup urut created_at ASC.
func (s *ArisanStore) ListParticipants(groupID string) ([]model.Participant, error) {
	rows, err := s.db.Query(`SELECT id, name, created_at, won_at FROM arisan_participants
		WHERE group_id = ? ORDER BY created_at ASC`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Participant, 0)
	for rows.Next() {
		var p model.Participant
		var won sql.NullString
		if err := rows.Scan(&p.ID, &p.Name, &p.CreatedAt, &won); err != nil {
			return nil, err
		}
		if won.Valid {
			p.WonAt = &won.String
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

// CountParticipants mengembalikan jumlah peserta grup.
func (s *ArisanStore) CountParticipants(groupID string) (int64, error) {
	var n int64
	err := s.db.QueryRow("SELECT COUNT(*) FROM arisan_participants WHERE group_id = ?", groupID).Scan(&n)
	return n, err
}

// HasParticipantName memeriksa nama duplikat (case-insensitive) di grup.
func (s *ArisanStore) HasParticipantName(groupID, name string) (bool, error) {
	var id string
	err := s.db.QueryRow("SELECT id FROM arisan_participants WHERE group_id = ? AND lower(name) = lower(?)",
		groupID, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// InsertParticipant menambah peserta baru.
func (s *ArisanStore) InsertParticipant(p model.Participant, groupID string) error {
	_, err := s.db.Exec(`INSERT INTO arisan_participants (id, group_id, name, created_at, won_at)
		VALUES (?, ?, ?, ?, NULL)`, p.ID, groupID, p.Name, p.CreatedAt)
	return err
}

// DeleteParticipant menghapus peserta (idempoten).
func (s *ArisanStore) DeleteParticipant(groupID, participantID string) error {
	_, err := s.db.Exec("DELETE FROM arisan_participants WHERE id = ? AND group_id = ?", participantID, groupID)
	return err
}

// ListDraws mengembalikan riwayat undian grup urut drawn_at DESC.
func (s *ArisanStore) ListDraws(groupID string) ([]model.Draw, error) {
	rows, err := s.db.Query(`SELECT id, participant_id, participant_name, drawn_at, cycle
		FROM arisan_draws WHERE group_id = ? ORDER BY drawn_at DESC`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Draw, 0)
	for rows.Next() {
		var d model.Draw
		if err := rows.Scan(&d.ID, &d.ParticipantID, &d.ParticipantName, &d.DrawnAt, &d.Cycle); err != nil {
			return nil, err
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

// DrawTx menjalankan satu undian secara atomik:
//   - pilih peserta eligible (won_at IS NULL) secara acak,
//   - tandai won_at,
//   - simpan riwayat draw (dengan prev_next_draw_at),
//   - perbarui next_draw_at + updated_at grup.
//
// Mengembalikan ErrNotFound bila grup bukan milik user, dan
// ErrNoEligible bila semua peserta sudah menang.
func (s *ArisanStore) DrawTx(userID, groupID, now, drawID, nextDrawAt string, cycle int64, prevNextDrawAt string) (model.Participant, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.Participant{}, err
	}
	defer tx.Rollback()

	// Ownership check + lock row within tx (SQLite serialises writers).
	var owner string
	if err := tx.QueryRow("SELECT user_id FROM arisan_groups WHERE id = ?", groupID).Scan(&owner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Participant{}, ErrNotFound
		}
		return model.Participant{}, err
	}
	if owner != userID {
		return model.Participant{}, ErrNotFound
	}

	var winner model.Participant
	var won sql.NullString
	err = tx.QueryRow(`SELECT id, name, created_at, won_at FROM arisan_participants
		WHERE group_id = ? AND won_at IS NULL ORDER BY RANDOM() LIMIT 1`, groupID).
		Scan(&winner.ID, &winner.Name, &winner.CreatedAt, &won)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Participant{}, ErrNoEligible
	}
	if err != nil {
		return model.Participant{}, err
	}

	if _, err := tx.Exec("UPDATE arisan_participants SET won_at = ? WHERE id = ? AND group_id = ?",
		now, winner.ID, groupID); err != nil {
		return model.Participant{}, err
	}
	if _, err := tx.Exec(`INSERT INTO arisan_draws
		(id, group_id, participant_id, participant_name, drawn_at, cycle, prev_next_draw_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		drawID, groupID, winner.ID, winner.Name, now, cycle, prevNextDrawAt); err != nil {
		return model.Participant{}, err
	}
	if _, err := tx.Exec("UPDATE arisan_groups SET next_draw_at = ?, updated_at = ? WHERE id = ? AND user_id = ?",
		nextDrawAt, now, groupID, userID); err != nil {
		return model.Participant{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Participant{}, err
	}
	winner.WonAt = &now
	return winner, nil
}

// LatestDrawInCycle mengembalikan draw terakhir di cycle tertentu.
func (s *ArisanStore) LatestDrawInCycle(groupID string, cycle int64) (id, participantID, drawnAt string, prevNext *string, err error) {
	var prev sql.NullString
	err = s.db.QueryRow(`SELECT id, participant_id, drawn_at, prev_next_draw_at
		FROM arisan_draws WHERE group_id = ? AND cycle = ?
		ORDER BY drawn_at DESC, rowid DESC LIMIT 1`, groupID, cycle).
		Scan(&id, &participantID, &drawnAt, &prev)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", nil, ErrNotFound
	}
	if err != nil {
		return "", "", "", nil, err
	}
	if prev.Valid {
		prevNext = &prev.String
	}
	return id, participantID, drawnAt, prevNext, nil
}

// ResetLatestDrawTx menghapus draw terakhir + mengembalikan status menang peserta
// + mengembalikan next_draw_at ke jadwal sebelumnya.
func (s *ArisanStore) ResetLatestDrawTx(userID, groupID, drawID, participantID, nextDrawAt, now string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM arisan_draws WHERE id = ? AND group_id = ?", drawID, groupID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE arisan_participants SET won_at = NULL WHERE id = ? AND group_id = ?",
		participantID, groupID); err != nil {
		return err
	}
	res, err := tx.Exec("UPDATE arisan_groups SET next_draw_at = ?, updated_at = ? WHERE id = ? AND user_id = ?",
		nextDrawAt, now, groupID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// ResetCycleTx mengosongkan won_at semua peserta dan menaikkan cycle.
func (s *ArisanStore) ResetCycleTx(userID, groupID, now string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE arisan_participants SET won_at = NULL WHERE group_id = ?", groupID); err != nil {
		return err
	}
	res, err := tx.Exec("UPDATE arisan_groups SET cycle = cycle + 1, updated_at = ? WHERE id = ? AND user_id = ?",
		now, groupID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// ErrNoEligible dikembalikan saat tidak ada peserta yang belum menang.
var ErrNoEligible = errors.New("no eligible participant")

// ImportGroup/ImportParticipant/ImportDraw dipakai skrip migrasi (opsional),
// memakai INSERT OR REPLACE agar aman dijalankan ulang.
func (s *ArisanStore) ImportGroup(g model.ArisanGroup) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO arisan_groups
		(id, user_id, name, amount, cadence, next_draw_at, cycle, race_duration_seconds, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ID, g.UserID, g.Name, g.Amount, g.Cadence, g.NextDrawAt, g.Cycle,
		g.RaceDurationSeconds, g.CreatedAt, g.UpdatedAt)
	return err
}

func (s *ArisanStore) ImportParticipant(p model.Participant, groupID string) error {
	var won any
	if p.WonAt != nil {
		won = *p.WonAt
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO arisan_participants
		(id, group_id, name, created_at, won_at) VALUES (?, ?, ?, ?, ?)`,
		p.ID, groupID, p.Name, p.CreatedAt, won)
	return err
}

func (s *ArisanStore) ImportDraw(d model.Draw, groupID, prevNextDrawAt string) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO arisan_draws
		(id, group_id, participant_id, participant_name, drawn_at, cycle, prev_next_draw_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.ID, groupID, d.ParticipantID, d.ParticipantName, d.DrawnAt, d.Cycle, strings.TrimSpace(prevNextDrawAt))
	return err
}
