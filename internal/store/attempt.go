package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

// ErrDuplicateAttempt means an attempt with the same nonce is already stored for
// the profile: the submission was made twice.
var ErrDuplicateAttempt = errors.New("assessment already submitted")

// AssessmentSave is everything one submitted assessment writes. It is stored in
// a single transaction: the evidence record, the path snapshots that follow from
// it and the attempt that ties them together. If any part fails, none is kept.
type AssessmentSave struct {
	Attempt  learning.Attempt   // ID, Evidence and SeqAfter are filled in
	Evidence *learning.Evidence // nil for an attempt that could not be scored
	Plans    []PlanSave
}

const attemptColumns = `id, profile_id, goal_id, step_id, skill_id, skill_name, aspect, level, probe_id, probe_version,
	format, nonce, answers, correct, total, outcome, method, evidence_id, counted, failure, detail, seq_before, seq_after, created_at`

// SaveAssessment stores an attempt and returns it as stored. A second save with
// the same profile and nonce fails with ErrDuplicateAttempt and writes nothing.
func (s *Store) SaveAssessment(ctx context.Context, save AssessmentSave) (learning.Attempt, error) {
	a := save.Attempt
	answers, err := json.Marshal(a.Answers)
	if err != nil {
		return learning.Attempt{}, fmt.Errorf("encode answers: %w", err)
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		var taken int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM attempts WHERE profile_id = ? AND nonce = ?`,
			a.Profile, a.Nonce).Scan(&taken); err != nil {
			return fmt.Errorf("check attempt: %w", err)
		}
		if taken > 0 {
			return ErrDuplicateAttempt
		}

		var evidenceID sql.NullInt64
		if save.Evidence != nil {
			id, err := appendEvidence(ctx, tx, *save.Evidence)
			if err != nil {
				return err
			}
			evidenceID = sql.NullInt64{Int64: id, Valid: true}
			a.Evidence = id
		}
		a.SeqAfter = a.SeqBefore
		for _, p := range save.Plans {
			seq, err := insertPlan(ctx, tx, a.Goal, p, a.At)
			if err != nil {
				return err
			}
			a.SeqAfter = seq
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO attempts (profile_id, goal_id, step_id, skill_id, skill_name, aspect, level, probe_id, probe_version,
				format, nonce, answers, correct, total, outcome, method, evidence_id, counted, failure, detail, seq_before, seq_after, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.Profile, a.Goal, a.StepID, a.Skill, a.Name, a.Aspect, a.Level, a.ProbeSet, a.Version,
			a.Format, a.Nonce, string(answers), a.Correct, a.Total, a.Outcome, a.Method, evidenceID, a.Counted,
			a.Failure, a.Detail, a.SeqBefore, a.SeqAfter, a.At.UTC().Format(time.RFC3339))
		if err != nil {
			return fmt.Errorf("save attempt: %w", err)
		}
		a.ID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return learning.Attempt{}, err
	}
	return a, nil
}

func scanAttempt(row scanner) (learning.Attempt, error) {
	var a learning.Attempt
	var answers, at string
	var evidence sql.NullInt64
	if err := row.Scan(&a.ID, &a.Profile, &a.Goal, &a.StepID, &a.Skill, &a.Name, &a.Aspect, &a.Level, &a.ProbeSet, &a.Version,
		&a.Format, &a.Nonce, &answers, &a.Correct, &a.Total, &a.Outcome, &a.Method, &evidence, &a.Counted,
		&a.Failure, &a.Detail, &a.SeqBefore, &a.SeqAfter, &at); err != nil {
		return learning.Attempt{}, err
	}
	if err := json.Unmarshal([]byte(answers), &a.Answers); err != nil {
		return learning.Attempt{}, fmt.Errorf("attempt %d: unreadable answers: %w", a.ID, err)
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return learning.Attempt{}, fmt.Errorf("attempt %d: bad timestamp: %w", a.ID, err)
	}
	a.Evidence, a.At = evidence.Int64, t
	return a, nil
}

// Attempt returns one attempt.
func (s *Store) Attempt(ctx context.Context, id int64) (learning.Attempt, error) {
	a, err := scanAttempt(s.db.QueryRowContext(ctx, `SELECT `+attemptColumns+` FROM attempts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return learning.Attempt{}, fmt.Errorf("attempt %d: %w", id, ErrNotFound)
	}
	return a, err
}

// AttemptByNonce finds the attempt a profile already submitted with this nonce.
func (s *Store) AttemptByNonce(ctx context.Context, profileID int64, nonce string) (learning.Attempt, bool, error) {
	a, err := scanAttempt(s.db.QueryRowContext(ctx,
		`SELECT `+attemptColumns+` FROM attempts WHERE profile_id = ? AND nonce = ?`, profileID, nonce))
	if errors.Is(err, sql.ErrNoRows) {
		return learning.Attempt{}, false, nil
	}
	return a, err == nil, err
}

// Attempts lists a profile's attempts, newest first.
func (s *Store) Attempts(ctx context.Context, profileID int64) ([]learning.Attempt, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+attemptColumns+` FROM attempts WHERE profile_id = ? ORDER BY id DESC`, profileID)
	if err != nil {
		return nil, fmt.Errorf("list attempts: %w", err)
	}
	defer rows.Close()
	var out []learning.Attempt
	for rows.Next() {
		a, err := scanAttempt(rows)
		if err != nil {
			return nil, fmt.Errorf("list attempts: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Plan returns one saved path version of a goal.
func (s *Store) Plan(ctx context.Context, goalID int64, seq int) (learning.Snapshot, error) {
	snap, err := scanPlan(s.db.QueryRowContext(ctx,
		`SELECT `+planColumns+` FROM plans WHERE goal_id = ? AND seq = ?`, goalID, seq))
	if errors.Is(err, sql.ErrNoRows) {
		return learning.Snapshot{}, fmt.Errorf("path %d of goal %d: %w", seq, goalID, ErrNotFound)
	}
	return snap, err
}
