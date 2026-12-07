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
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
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

	// Schema 2: profiles, append-only evidence, confirmation and route choices.
	// Goals saved before profiles existed are kept and attached to one imported
	// profile; they are not marked confirmed, because nobody confirmed them.
	`CREATE TABLE profiles (
		id             INTEGER PRIMARY KEY,
		name           TEXT NOT NULL,
		headline       TEXT NOT NULL DEFAULT '',
		experience     TEXT NOT NULL DEFAULT '',
		years          INTEGER NOT NULL DEFAULT 0 CHECK (years BETWEEN 0 AND 60),
		weekly_minutes INTEGER NOT NULL DEFAULT 300 CHECK (weekly_minutes BETWEEN 0 AND 4800),
		created_at     TEXT NOT NULL,
		updated_at     TEXT NOT NULL
	) STRICT;
	INSERT INTO profiles (name, headline, created_at, updated_at)
		SELECT 'Imported profile', 'Created for goals saved before profiles existed',
			strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE EXISTS (SELECT 1 FROM goals);
	ALTER TABLE goals ADD COLUMN profile_id INTEGER REFERENCES profiles(id);
	ALTER TABLE goals ADD COLUMN rev INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE goals ADD COLUMN confirmed_rev INTEGER;
	UPDATE goals SET profile_id = (SELECT MIN(id) FROM profiles);
	CREATE TRIGGER goals_need_profile BEFORE INSERT ON goals WHEN NEW.profile_id IS NULL
		BEGIN SELECT RAISE(ABORT, 'a goal needs a profile'); END;
	CREATE TRIGGER goals_keep_profile BEFORE UPDATE OF profile_id ON goals WHEN OLD.profile_id IS NOT NEW.profile_id
		BEGIN SELECT RAISE(ABORT, 'a goal cannot move to another profile'); END;
	CREATE TABLE evidence (
		id         INTEGER PRIMARY KEY,
		profile_id INTEGER NOT NULL REFERENCES profiles(id),
		skill_id   TEXT NOT NULL,
		skill_name TEXT NOT NULL,
		aspect     TEXT NOT NULL CHECK (aspect IN ('concept','practice')),
		kind       TEXT NOT NULL CHECK (kind IN ('self_report','pass','fail','mixed','completion','retraction')),
		level      INTEGER NOT NULL CHECK (level BETWEEN 0 AND 3),
		ref        TEXT NOT NULL DEFAULT '',
		goal_id    INTEGER NOT NULL DEFAULT 0,
		retracts   INTEGER NOT NULL DEFAULT 0,
		note       TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	) STRICT;
	CREATE INDEX evidence_by_profile ON evidence (profile_id, id);
	CREATE TRIGGER evidence_no_update BEFORE UPDATE ON evidence
		BEGIN SELECT RAISE(ABORT, 'evidence is append-only'); END;
	CREATE TRIGGER evidence_no_delete BEFORE DELETE ON evidence
		BEGIN SELECT RAISE(ABORT, 'evidence is append-only'); END;
	CREATE TABLE alt_choices (
		goal_id   INTEGER NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
		alt_group INTEGER NOT NULL,
		skill_id  TEXT NOT NULL,
		PRIMARY KEY (goal_id, alt_group)
	) STRICT;`,

	// Schema 3: immutable learning-path snapshots, numbered per goal.
	`CREATE TABLE plans (
		id         INTEGER PRIMARY KEY,
		goal_id    INTEGER NOT NULL REFERENCES goals(id),
		seq        INTEGER NOT NULL,
		trigger    TEXT NOT NULL,
		plan_hash  TEXT NOT NULL,
		body       TEXT NOT NULL,
		created_at TEXT NOT NULL,
		UNIQUE (goal_id, seq)
	) STRICT;
	CREATE TRIGGER plans_no_update BEFORE UPDATE ON plans
		BEGIN SELECT RAISE(ABORT, 'a path snapshot is immutable'); END;
	CREATE TRIGGER plans_no_delete BEFORE DELETE ON plans
		BEGIN SELECT RAISE(ABORT, 'a path snapshot is immutable'); END;`,

	// Schema 4: assessment attempts. An attempt is written once, together with the
	// evidence it produced and the path snapshots that followed. The triggers keep
	// it consistent with that evidence and with its goal's profile, so an attempt
	// cannot point at another profile's data, or at another skill or level than the
	// evidence it explains. outcome 'unscored' marks an answer that could not be
	// judged (written assessments): it has no evidence and no effect on any level.
	`CREATE TABLE attempts (
		id            INTEGER PRIMARY KEY,
		profile_id    INTEGER NOT NULL REFERENCES profiles(id),
		goal_id       INTEGER NOT NULL REFERENCES goals(id),
		step_id       TEXT NOT NULL DEFAULT '',
		skill_id      TEXT NOT NULL,
		skill_name    TEXT NOT NULL,
		aspect        TEXT NOT NULL CHECK (aspect IN ('concept','practice')),
		level         INTEGER NOT NULL CHECK (level BETWEEN 1 AND 3),
		probe_id      TEXT NOT NULL CHECK (probe_id <> ''),
		probe_version INTEGER NOT NULL CHECK (probe_version >= 1),
		format        TEXT NOT NULL CHECK (format IN ('keyed','rubric')),
		nonce         TEXT NOT NULL CHECK (nonce <> ''),
		answers       TEXT NOT NULL,
		correct       INTEGER NOT NULL DEFAULT 0,
		total         INTEGER NOT NULL DEFAULT 0,
		outcome       TEXT NOT NULL CHECK (outcome IN ('pass','mixed','fail','unscored')),
		method        TEXT NOT NULL,
		evidence_id   INTEGER UNIQUE REFERENCES evidence(id),
		counted       INTEGER NOT NULL CHECK (counted IN (0,1)),
		failure       TEXT NOT NULL DEFAULT '',
		detail        TEXT NOT NULL DEFAULT '',
		seq_before    INTEGER NOT NULL DEFAULT 0,
		seq_after     INTEGER NOT NULL DEFAULT 0,
		created_at    TEXT NOT NULL,
		UNIQUE (profile_id, nonce),
		CHECK ((outcome = 'unscored') = (evidence_id IS NULL))
	) STRICT;
	CREATE INDEX attempts_by_profile ON attempts (profile_id, id);
	CREATE TRIGGER attempts_no_update BEFORE UPDATE ON attempts
		BEGIN SELECT RAISE(ABORT, 'an attempt is immutable'); END;
	CREATE TRIGGER attempts_no_delete BEFORE DELETE ON attempts
		BEGIN SELECT RAISE(ABORT, 'an attempt is immutable'); END;
	CREATE TRIGGER attempts_match_goal BEFORE INSERT ON attempts
		WHEN NOT EXISTS (SELECT 1 FROM goals WHERE id = NEW.goal_id AND profile_id = NEW.profile_id)
		BEGIN SELECT RAISE(ABORT, 'an attempt must belong to its goal''s profile'); END;
	CREATE TRIGGER attempts_match_evidence BEFORE INSERT ON attempts
		WHEN NEW.evidence_id IS NOT NULL AND NOT EXISTS (
			SELECT 1 FROM evidence WHERE id = NEW.evidence_id AND profile_id = NEW.profile_id
				AND skill_id = NEW.skill_id AND aspect = NEW.aspect AND level = NEW.level
				AND ref = NEW.probe_id AND kind = NEW.outcome)
		BEGIN SELECT RAISE(ABORT, 'an attempt must match the evidence it produced'); END;`,

	// Schema 5: an optional preparation deadline for a goal, a calendar date. It
	// only adds a column, so every earlier row is kept and starts with no deadline.
	`ALTER TABLE goals ADD COLUMN deadline TEXT NOT NULL DEFAULT ''
		CHECK (deadline = '' OR deadline GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]');`,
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
	if _, err := s.Profile(ctx, g.ProfileID); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO goals (profile_id, kind, title, source_text, source, note, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		g.ProfileID, g.Kind, g.Title, g.Text, g.Source, g.Note, g.CreatedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("save goal: %w", err)
	}
	return res.LastInsertId()
}

const goalColumns = `id, profile_id, kind, title, source_text, source, note, created_at, rev, confirmed_rev, deadline`

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface{ Scan(...any) error }

func scanGoal(row scanner) (learning.Goal, error) {
	var g learning.Goal
	var created string
	var confirmed sql.NullInt64
	if err := row.Scan(&g.ID, &g.ProfileID, &g.Kind, &g.Title, &g.Text, &g.Source, &g.Note, &created,
		&g.Revision, &confirmed, &g.Deadline); err != nil {
		return learning.Goal{}, err
	}
	g.Confirmed, g.ConfirmedRev = confirmed.Valid, int(confirmed.Int64)
	at, err := time.Parse(time.RFC3339, created)
	if err != nil {
		return learning.Goal{}, fmt.Errorf("goal %d: bad timestamp: %w", g.ID, err)
	}
	g.CreatedAt = at
	return g, nil
}

// SetDeadline sets a goal's preparation deadline (YYYY-MM-DD), or clears it with
// an empty string. It changes nothing else: a deadline is not part of the path.
func (s *Store) SetDeadline(ctx context.Context, id int64, date string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE goals SET deadline = ? WHERE id = ?`, date, id)
	if err != nil {
		return fmt.Errorf("set deadline: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return fmt.Errorf("goal %d: %w", id, ErrNotFound)
	}
	return nil
}

// Goal returns one goal.
func (s *Store) Goal(ctx context.Context, id int64) (learning.Goal, error) {
	g, err := scanGoal(s.db.QueryRowContext(ctx, `SELECT `+goalColumns+` FROM goals WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return learning.Goal{}, fmt.Errorf("goal %d: %w", id, ErrNotFound)
	}
	return g, err
}

// Goals returns the goals of one profile, or of all profiles when profileID is
// zero, newest first.
func (s *Store) Goals(ctx context.Context, profileID int64) ([]learning.Goal, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+goalColumns+` FROM goals WHERE (? = 0 OR profile_id = ?) ORDER BY id DESC`, profileID, profileID)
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
		if err := bumpRevision(ctx, tx, goalID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM requirements WHERE goal_id = ? AND touched = 0 AND removed = 0`, goalID); err != nil {
			return fmt.Errorf("replace requirements: %w", err)
		}
		kept, err := keptGroups(ctx, tx, goalID)
		if err != nil {
			return err
		}
		for _, r := range learning.SeparateGroups(reqs, kept) {
			if _, err := tx.ExecContext(ctx, insertRequirement+` ON CONFLICT (goal_id, skill_id) DO NOTHING`,
				requirementArgs(goalID, r, false)...); err != nil {
				return fmt.Errorf("save requirement %s: %w", r.Skill, err)
			}
		}
		return pruneChoices(ctx, tx, goalID)
	})
}

// keptGroups returns the skill and alternative group of each requirement the
// developer kept: the ones a new proposal must not merge with by accident.
func keptGroups(ctx context.Context, tx *sql.Tx, goalID int64) ([]learning.Requirement, error) {
	rows, err := tx.QueryContext(ctx, `SELECT skill_id, alt_group FROM requirements WHERE goal_id = ? AND removed = 0`, goalID)
	if err != nil {
		return nil, fmt.Errorf("list kept requirements: %w", err)
	}
	defer rows.Close()
	var kept []learning.Requirement
	for rows.Next() {
		var r learning.Requirement
		if err := rows.Scan(&r.Skill, &r.AltGroup); err != nil {
			return nil, fmt.Errorf("list kept requirements: %w", err)
		}
		kept = append(kept, r)
	}
	return kept, rows.Err()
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

// bumpRevision records that the requirements changed, which makes any earlier
// confirmation out of date.
func bumpRevision(ctx context.Context, tx *sql.Tx, goalID int64) error {
	res, err := tx.ExecContext(ctx, `UPDATE goals SET rev = rev + 1 WHERE id = ?`, goalID)
	if err != nil {
		return fmt.Errorf("update goal revision: %w", err)
	}
	return expectOne(res, "goal")
}

// pruneChoices forgets route choices that no longer name a member of their
// group that is required or nice to have. Without it a requirement that left a
// group and later came back would silently bring an old choice with it.
func pruneChoices(ctx context.Context, tx *sql.Tx, goalID int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM alt_choices WHERE goal_id = ? AND NOT EXISTS (
		SELECT 1 FROM requirements r
		WHERE r.goal_id = alt_choices.goal_id AND r.skill_id = alt_choices.skill_id AND r.alt_group = alt_choices.alt_group
			AND r.removed = 0 AND r.importance IN ('must', 'nice'))`, goalID)
	if err != nil {
		return fmt.Errorf("forget outdated route choices: %w", err)
	}
	return nil
}

// AddRequirement adds a requirement the user entered, reviving it if it had
// been removed.
func (s *Store) AddRequirement(ctx context.Context, goalID int64, r learning.Requirement) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := bumpRevision(ctx, tx, goalID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, insertRequirement+`
			ON CONFLICT (goal_id, skill_id) DO UPDATE SET
				concept_level = excluded.concept_level, practice_level = excluded.practice_level,
				importance = excluded.importance, origin = excluded.origin, quote = '',
				alt_group = excluded.alt_group, touched = 1, removed = 0`,
			requirementArgs(goalID, r, true)...)
		if err != nil {
			return fmt.Errorf("add requirement: %w", err)
		}
		return pruneChoices(ctx, tx, goalID)
	})
}

// UpdateRequirement stores the user's correction.
func (s *Store) UpdateRequirement(ctx context.Context, goalID, id int64, concept, practice learning.Level, importance learning.Importance, altGroup int) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE requirements SET concept_level = ?, practice_level = ?, importance = ?,
				alt_group = CASE WHEN ? < 0 THEN alt_group ELSE ? END, touched = 1
			WHERE id = ? AND goal_id = ? AND removed = 0`, concept, practice, importance, altGroup, altGroup, id, goalID)
		if err != nil {
			return fmt.Errorf("update requirement: %w", err)
		}
		if err := expectOne(res, "requirement"); err != nil {
			return err
		}
		if err := bumpRevision(ctx, tx, goalID); err != nil {
			return err
		}
		return pruneChoices(ctx, tx, goalID)
	})
}

// RemoveRequirement hides a requirement and keeps it from coming back.
func (s *Store) RemoveRequirement(ctx context.Context, goalID, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE requirements SET removed = 1 WHERE id = ? AND goal_id = ? AND removed = 0`, id, goalID)
		if err != nil {
			return fmt.Errorf("remove requirement: %w", err)
		}
		if err := expectOne(res, "requirement"); err != nil {
			return err
		}
		if err := bumpRevision(ctx, tx, goalID); err != nil {
			return err
		}
		return pruneChoices(ctx, tx, goalID)
	})
}

// Why a confirmation was refused.
var (
	ErrUndecided  = errors.New("some requirements are still unconfirmed")
	ErrNoneNeeded = errors.New("no requirement is required or nice to have")
	ErrNoTarget   = errors.New("a required or nice-to-have requirement has no target level")
)

// ConfirmRequirements records that the developer reviewed and accepts the
// current requirements. Every requirement is marked as the developer's own, so
// a later model retry cannot replace it. It refuses while any requirement is
// still unconfirmed, because a proposal must not turn into a requirement
// without a decision, and while a required or nice-to-have one asks for no
// level at all, because it would silently produce no work (audit finding G-08).
func (s *Store) ConfirmRequirements(ctx context.Context, goalID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var undecided, needed, untargeted int
		err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(importance = 'unconfirmed'), 0), COALESCE(SUM(importance IN ('must','nice')), 0),
				COALESCE(SUM(importance IN ('must','nice') AND concept_level = 0 AND practice_level = 0), 0)
			FROM requirements WHERE goal_id = ? AND removed = 0`, goalID).Scan(&undecided, &needed, &untargeted)
		if err != nil {
			return fmt.Errorf("check requirements: %w", err)
		}
		switch {
		case undecided > 0:
			return ErrUndecided
		case needed == 0:
			return ErrNoneNeeded
		case untargeted > 0:
			return ErrNoTarget
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE requirements SET touched = 1 WHERE goal_id = ? AND removed = 0`, goalID); err != nil {
			return fmt.Errorf("lock requirements: %w", err)
		}
		res, err := tx.ExecContext(ctx, `UPDATE goals SET confirmed_rev = rev WHERE id = ?`, goalID)
		if err != nil {
			return fmt.Errorf("confirm: %w", err)
		}
		return expectOne(res, "goal")
	})
}

// AltChoices returns the developer's chosen alternative for each group.
func (s *Store) AltChoices(ctx context.Context, goalID int64) (map[int]taxonomy.ID, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT alt_group, skill_id FROM alt_choices WHERE goal_id = ?`, goalID)
	if err != nil {
		return nil, fmt.Errorf("list route choices: %w", err)
	}
	defer rows.Close()
	out := map[int]taxonomy.ID{}
	for rows.Next() {
		var group int
		var skill taxonomy.ID
		if err := rows.Scan(&group, &skill); err != nil {
			return nil, fmt.Errorf("list route choices: %w", err)
		}
		out[group] = skill
	}
	return out, rows.Err()
}

// SetAltChoice records which alternative of a group the developer prefers.
func (s *Store) SetAltChoice(ctx context.Context, goalID int64, group int, skill taxonomy.ID) error {
	if _, err := s.Goal(ctx, goalID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO alt_choices (goal_id, alt_group, skill_id) VALUES (?, ?, ?)
		ON CONFLICT (goal_id, alt_group) DO UPDATE SET skill_id = excluded.skill_id`, goalID, group, skill)
	if err != nil {
		return fmt.Errorf("save route choice: %w", err)
	}
	return nil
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
