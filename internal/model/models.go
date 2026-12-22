package model

// ArisanGroup is a draw group owned by one user.
// JSON names match the existing my-notes API contract (camelCase).
type ArisanGroup struct {
	ID                   string `json:"id"`
	UserID               string `json:"-"`
	Name                 string `json:"name"`
	Amount               int64  `json:"amount"`
	Cadence              string `json:"cadence"`
	NextDrawAt           string `json:"nextDrawAt"`
	Cycle                int64  `json:"cycle"`
	RaceDurationSeconds  int64  `json:"raceDurationSeconds"`
	ParticipantCount     int64  `json:"participantCount"`
	WinnerCount          int64  `json:"winnerCount"`
	CreatedAt            string `json:"createdAt"`
	UpdatedAt            string `json:"updatedAt"`
}

// Participant is one member of an arisan group.
type Participant struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	CreatedAt string  `json:"createdAt"`
	WonAt     *string `json:"wonAt"`
}

// Draw is one draw result; ParticipantName is a snapshot.
type Draw struct {
	ID              string `json:"id"`
	ParticipantID   string `json:"participantId"`
	ParticipantName string `json:"participantName"`
	DrawnAt         string `json:"drawnAt"`
	Cycle           int64  `json:"cycle"`
}

// ArisanList is the GET /api/arisan payload.
type ArisanList struct {
	Groups []ArisanGroup `json:"groups"`
}

// ArisanState is the GET /api/arisan/{id} payload.
type ArisanState struct {
	Group        ArisanGroup   `json:"group"`
	Participants []Participant `json:"participants"`
	Draws        []Draw        `json:"draws"`
}

// DrawResult is the POST /api/arisan/{id}/draw payload.
type DrawResult struct {
	Winner       Participant   `json:"winner"`
	Draw         Draw          `json:"draw"`
	Group        ArisanGroup   `json:"group"`
	Participants []Participant `json:"participants"`
	Draws        []Draw        `json:"draws"`
}
