// Package store persists goals and requirements in SQLite using plain SQL.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver; no C compiler needed

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

// ErrNotFound is returned when a goal or requirement does not exist.
var ErrNotFound = errors.New("not found")

// Each entry upgrades the schema by one version. Never edit a released entry;
// append a new one.
var migrations = []string{
	`CREATE TABLE goals (
		id          INTEGER PRIMARY KEY,
		kind        TEXT NOT NULL,
		title       TEXT NOT NULL,
		source_text TEXT NOT NULL,
		source      TEXT NOT NULL CHECK (source IN ('none','live','fallback')),
		note        TEXT NOT NULL DEFAULT '',
		created_at  TEXT NOT NULL
	) STRICT;
	CREATE TABLE requirements (
		id             INTEGER PRIMARY KEY,
		goal_id        INTEGER NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
		skill_id       TEXT NOT NULL,
		skill_name     TEXT NOT NULL,
		concept_level  INTEGER NOT NULL CHECK (concept_level BETWEEN 0 AND 3),
		practice_level INTEGER NOT NULL CHECK (practice_level BETWEEN 0 AND 3),
		importance     TEXT NOT NULL CHECK (importance IN ('must','nice','not_required','unconfirmed')),
		origin         TEXT NOT NULL CHECK (origin IN ('explicit','inferred','manual')),
		quote          TEXT NOT NULL DEFAULT '',
		alt_group      INTEGER NOT NULL DEFAULT 0,
		touched        INTEGER NOT NULL DEFAULT 0, -- the user added or changed it
		removed        INTEGER NOT NULL DEFAULT 0,
		UNIQUE (goal_id, skill_id)
	) STRICT;
	CREATE TABLE llm_calls (
		id            INTEGER PRIMARY KEY,
		operation     TEXT NOT NULL,
		model         TEXT NOT NULL,
		outcome       TEXT NOT NULL,
		input_tokens  INTEGER NOT NULL,
		output_tokens INTEGER NOT NULL,
		duration_ms   INTEGER NOT NULL,
		created_at    TEXT NOT NULL
	) STRICT;`,
}

// Store is safe for concurrent use.
type Store struct{ db *sql.DB }

// Open opens or creates the database at path and brings its schema up to date.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// SQLite allows one writer. One connection avoids "database is locked".
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return s, nil
}

// Close releases the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version > len(migrations) {
		return fmt.Errorf("database schema %d is newer than this program (%d)", version, len(migrations))
	}
	for i := version; i < len(migrations); i++ {
		err := s.inTx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
				return err
			}
			// PRAGMA does not accept placeholders; i is our own integer.
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1))
			return err
		})
		if err != nil {
			return fmt.Errorf("migrate to schema %d: %w", i+1, err)
		}
	}
	return nil
}

// inTx runs fn in a transaction, committing only if it returns nil.
func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after a successful Commit

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateGoal saves a goal and returns its ID.
func (s *Store) CreateGoal(ctx context.Context, g learning.Goal) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO goals (kind, title, source_text, source, note, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		g.Kind, g.Title, g.Text, g.Source, g.Note, g.CreatedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("save goal: %w", err)
	}
	return res.LastInsertId()
}

const goalColumns = `id, kind, title, source_text, source, note, created_at`

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface{ Scan(...any) error }

func scanGoal(row scanner) (learning.Goal, error) {
	var g learning.Goal
	var created string
	if err := row.Scan(&g.ID, &g.Kind, &g.Title, &g.Text, &g.Source, &g.Note, &created); err != nil {
		return learning.Goal{}, err
	}
	at, err := time.Parse(time.RFC3339, created)
	if err != nil {
		return learning.Goal{}, fmt.Errorf("goal %d: bad timestamp: %w", g.ID, err)
	}
	g.CreatedAt = at
	return g, nil
}

// Goal returns one goal.
func (s *Store) Goal(ctx context.Context, id int64) (learning.Goal, error) {
	g, err := scanGoal(s.db.QueryRowContext(ctx, `SELECT `+goalColumns+` FROM goals WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return learning.Goal{}, fmt.Errorf("goal %d: %w", id, ErrNotFound)
	}
	return g, err
}

// Goals returns all goals, newest first.
func (s *Store) Goals(ctx context.Context) ([]learning.Goal, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+goalColumns+` FROM goals ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list goals: %w", err)
	}
	defer rows.Close()

	var goals []learning.Goal
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			return nil, fmt.Errorf("list goals: %w", err)
		}
		goals = append(goals, g)
	}
	return goals, rows.Err()
}

// Requirement is a stored requirement.
type Requirement struct {
	learning.Requirement // embedded: its fields are promoted to this struct

	ID      int64
	Touched bool
}

// Requirements returns a goal's requirements that have not been removed.
func (s *Store) Requirements(ctx context.Context, goalID int64) ([]Requirement, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, skill_id, skill_name, concept_level, practice_level, importance, origin, quote, alt_group, touched
		FROM requirements WHERE goal_id = ? AND removed = 0 ORDER BY id`, goalID)
	if err != nil {
		return nil, fmt.Errorf("list requirements: %w", err)
	}
	defer rows.Close()

	var reqs []Requirement
	for rows.Next() {
		var r Requirement
		if err := rows.Scan(&r.ID, &r.Skill, &r.Name, &r.Concept, &r.Practice, &r.Importance,
			&r.Origin, &r.Quote, &r.AltGroup, &r.Touched); err != nil {
			return nil, fmt.Errorf("list requirements: %w", err)
		}
		reqs = append(reqs, r)
	}
	return reqs, rows.Err()
}

const insertRequirement = `
	INSERT INTO requirements
		(goal_id, skill_id, skill_name, concept_level, practice_level, importance, origin, quote, alt_group, touched)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func requirementArgs(goalID int64, r learning.Requirement, touched bool) []any {
	return []any{goalID, r.Skill, r.Name, r.Concept, r.Practice, r.Importance, r.Origin, r.Quote, r.AltGroup, touched}
}

// SaveExtraction replaces the requirements the user has not touched. Anything
// the user added, changed or removed stays as they left it.
func (s *Store) SaveExtraction(ctx context.Context, goalID int64, source learning.Source, note string, reqs []learning.Requirement) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := updateGoal(ctx, tx, goalID, source, note); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM requirements WHERE goal_id = ? AND touched = 0 AND removed = 0`, goalID); err != nil {
			return fmt.Errorf("replace requirements: %w", err)
		}
		for _, r := range reqs {
			if _, err := tx.ExecContext(ctx, insertRequirement+` ON CONFLICT (goal_id, skill_id) DO NOTHING`,
				requirementArgs(goalID, r, false)...); err != nil {
				return fmt.Errorf("save requirement %s: %w", r.Skill, err)
			}
		}
		return nil
	})
}

// SetNote records what happened without changing any requirement.
func (s *Store) SetNote(ctx context.Context, goalID int64, source learning.Source, note string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error { return updateGoal(ctx, tx, goalID, source, note) })
}

func updateGoal(ctx context.Context, tx *sql.Tx, id int64, source learning.Source, note string) error {
	res, err := tx.ExecContext(ctx, `UPDATE goals SET source = ?, note = ? WHERE id = ?`, source, note, id)
	if err != nil {
		return fmt.Errorf("update goal: %w", err)
	}
	return expectOne(res, "goal")
}

// AddRequirement adds a requirement the user entered, reviving it if it had
// been removed.
func (s *Store) AddRequirement(ctx context.Context, goalID int64, r learning.Requirement) error {
	_, err := s.db.ExecContext(ctx, insertRequirement+`
		ON CONFLICT (goal_id, skill_id) DO UPDATE SET
			concept_level = excluded.concept_level, practice_level = excluded.practice_level,
			importance = excluded.importance, origin = excluded.origin, quote = '',
			alt_group = 0, touched = 1, removed = 0`,
		requirementArgs(goalID, r, true)...)
	if err != nil {
		return fmt.Errorf("add requirement: %w", err)
	}
	return nil
}

// UpdateRequirement stores the user's correction.
func (s *Store) UpdateRequirement(ctx context.Context, goalID, id int64, concept, practice learning.Level, importance learning.Importance) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE requirements SET concept_level = ?, practice_level = ?, importance = ?, touched = 1
		WHERE id = ? AND goal_id = ? AND removed = 0`, concept, practice, importance, id, goalID)
	if err != nil {
		return fmt.Errorf("update requirement: %w", err)
	}
	return expectOne(res, "requirement")
}

// RemoveRequirement hides a requirement and keeps it from coming back.
func (s *Store) RemoveRequirement(ctx context.Context, goalID, id int64) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE requirements SET removed = 1 WHERE id = ? AND goal_id = ? AND removed = 0`, id, goalID)
	if err != nil {
		return fmt.Errorf("remove requirement: %w", err)
	}
	return expectOne(res, "requirement")
}

func expectOne(res sql.Result, what string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("%s: %w", what, ErrNotFound)
	}
	return nil
}

// Call is the usage record of one model call. It holds no prompt or reply text.
type Call struct {
	Operation    string
	Model        string
	Outcome      string
	InputTokens  int
	OutputTokens int
	Duration     time.Duration
	At           time.Time
}

// RecordCall appends a usage record.
func (s *Store) RecordCall(ctx context.Context, c Call) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO llm_calls (operation, model, outcome, input_tokens, output_tokens, duration_ms, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.Operation, c.Model, c.Outcome, c.InputTokens, c.OutputTokens,
		c.Duration.Milliseconds(), c.At.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("record call: %w", err)
	}
	return nil
}

// Calls returns usage records in the order they happened.
func (s *Store) Calls(ctx context.Context) ([]Call, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT operation, model, outcome, input_tokens, output_tokens, duration_ms FROM llm_calls ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list calls: %w", err)
	}
	defer rows.Close()

	var calls []Call
	for rows.Next() {
		var c Call
		var ms int64
		if err := rows.Scan(&c.Operation, &c.Model, &c.Outcome, &c.InputTokens, &c.OutputTokens, &ms); err != nil {
			return nil, fmt.Errorf("list calls: %w", err)
		}
		c.Duration = time.Duration(ms) * time.Millisecond
		calls = append(calls, c)
	}
	return calls, rows.Err()
}
