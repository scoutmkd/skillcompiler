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

// planBody is what a snapshot keeps as JSON: a document that is written once
// and read whole, so it does not need columns of its own.
type planBody struct {
	Plan    learning.Plan     `json:"plan"`
	Changes []learning.Change `json:"changes"`
}

// PlanSave is one snapshot to store.
type PlanSave struct {
	Trigger string
	Plan    learning.Plan
	Changes []learning.Change
}

// SavePlan stores a new path snapshot for a goal and returns its number. Any
// evidence records are written in the same transaction: either the path and
// the facts that led to it are saved together, or nothing is. Snapshots are
// never changed afterwards; the database refuses it.
func (s *Store) SavePlan(ctx context.Context, goalID int64, trigger string, plan learning.Plan, changes []learning.Change, at time.Time, evidence ...learning.Evidence) (int, error) {
	seqs, err := s.SavePlans(ctx, goalID, at, []PlanSave{{trigger, plan, changes}}, evidence)
	if err != nil {
		return 0, err
	}
	return seqs[0], nil
}

// SavePlans stores several snapshots in order, with the evidence they follow
// from, in one transaction. It returns the number of each snapshot.
func (s *Store) SavePlans(ctx context.Context, goalID int64, at time.Time, saves []PlanSave, evidence []learning.Evidence) ([]int, error) {
	var seqs []int
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		for _, e := range evidence {
			if _, err := appendEvidence(ctx, tx, e); err != nil {
				return err
			}
		}
		seqs = seqs[:0]
		for _, save := range saves {
			seq, err := insertPlan(ctx, tx, goalID, save, at)
			if err != nil {
				return err
			}
			seqs = append(seqs, seq)
		}
		return nil
	})
	return seqs, err
}

// insertPlan numbers and stores one snapshot inside a transaction.
func insertPlan(ctx context.Context, tx *sql.Tx, goalID int64, save PlanSave, at time.Time) (int, error) {
	body, err := json.Marshal(planBody{Plan: save.Plan, Changes: save.Changes})
	if err != nil {
		return 0, fmt.Errorf("encode path: %w", err)
	}
	var seq int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(seq), 0) + 1 FROM plans WHERE goal_id = ?`, goalID).Scan(&seq); err != nil {
		return 0, fmt.Errorf("number path: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO plans (goal_id, seq, trigger, plan_hash, body, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		goalID, seq, save.Trigger, save.Plan.Hash(), string(body), at.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("save path: %w", err)
	}
	return seq, nil
}

const planColumns = `id, goal_id, seq, trigger, plan_hash, body, created_at`

func scanPlan(row scanner) (learning.Snapshot, error) {
	var snap learning.Snapshot
	var body, at string
	if err := row.Scan(&snap.ID, &snap.GoalID, &snap.Seq, &snap.Trigger, &snap.Hash, &body, &at); err != nil {
		return learning.Snapshot{}, err
	}
	var doc planBody
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		return learning.Snapshot{}, fmt.Errorf("path %d: unreadable: %w", snap.ID, err)
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return learning.Snapshot{}, fmt.Errorf("path %d: bad timestamp: %w", snap.ID, err)
	}
	snap.Plan, snap.Changes, snap.At = doc.Plan, doc.Changes, t
	return snap, nil
}

// LatestPlan returns a goal's newest path, if it has one.
func (s *Store) LatestPlan(ctx context.Context, goalID int64) (learning.Snapshot, bool, error) {
	snap, err := scanPlan(s.db.QueryRowContext(ctx,
		`SELECT `+planColumns+` FROM plans WHERE goal_id = ? ORDER BY seq DESC LIMIT 1`, goalID))
	if errors.Is(err, sql.ErrNoRows) {
		return learning.Snapshot{}, false, nil
	}
	return snap, err == nil, err
}

// Plans returns every path a goal has had, newest first.
func (s *Store) Plans(ctx context.Context, goalID int64) ([]learning.Snapshot, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+planColumns+` FROM plans WHERE goal_id = ? ORDER BY seq DESC`, goalID)
	if err != nil {
		return nil, fmt.Errorf("list paths: %w", err)
	}
	defer rows.Close()
	var out []learning.Snapshot
	for rows.Next() {
		snap, err := scanPlan(rows)
		if err != nil {
			return nil, fmt.Errorf("list paths: %w", err)
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}
