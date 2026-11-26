package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/CrisH2307/repetition-study/internal/teach"
)

var _ teach.SessionLoader = (*Store)(nil)

// LoadSession reads a teach session back so the engine can rebuild it after
// an API restart. An unknown id returns pgx.ErrNoRows.
func (s *Store) LoadSession(ctx context.Context, sessionID string) (teach.SavedSession, error) {
	var out teach.SavedSession
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT concept_id, status FROM teach_sessions WHERE id = $1`, sessionID).
		Scan(&out.ConceptID, &status); err != nil {
		return out, err
	}
	out.Finished = status == "finished"
	rows, err := s.pool.Query(ctx, `SELECT tc.id, tc.session_id, tc.concept_id, tc.student_text, tc.turn_no, tt.transcript, tt.latex
		FROM taught_claims tc JOIN teach_turns tt ON tt.session_id = tc.session_id AND tt.turn_no = tc.turn_no
		WHERE tc.session_id = $1 ORDER BY tc.turn_no`, sessionID)
	if err != nil {
		return out, err
	}
	out.Turns, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (t teach.SavedTurn, err error) {
		err = r.Scan(&t.Claim.ID, &t.Claim.SessionID, &t.Claim.ConceptID, &t.Claim.StudentText, &t.Claim.TurnNo, &t.Transcript, &t.LaTeX)
		return
	})
	return out, err
}
