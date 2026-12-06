package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

const profileColumns = `id, name, headline, experience, years, weekly_minutes, created_at, updated_at`

func scanProfile(row scanner) (learning.Profile, error) {
	var p learning.Profile
	var created, updated string
	if err := row.Scan(&p.ID, &p.Name, &p.Headline, &p.Experience, &p.Years, &p.WeeklyMinutes, &created, &updated); err != nil {
		return learning.Profile{}, err
	}
	var err error
	if p.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
		return learning.Profile{}, fmt.Errorf("profile %d: bad timestamp: %w", p.ID, err)
	}
	if p.UpdatedAt, err = time.Parse(time.RFC3339, updated); err != nil {
		return learning.Profile{}, fmt.Errorf("profile %d: bad timestamp: %w", p.ID, err)
	}
	return p, nil
}

// CreateProfile saves a profile and returns its ID.
func (s *Store) CreateProfile(ctx context.Context, p learning.Profile) (int64, error) {
	at := p.CreatedAt.UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO profiles (name, headline, experience, years, weekly_minutes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, p.Name, p.Headline, p.Experience, p.Years, p.WeeklyMinutes, at, at)
	if err != nil {
		return 0, fmt.Errorf("save profile: %w", err)
	}
	return res.LastInsertId()
}

// UpdateProfile replaces the descriptive fields of a profile. Evidence is not
// touched.
func (s *Store) UpdateProfile(ctx context.Context, p learning.Profile) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE profiles SET name = ?, headline = ?, experience = ?, years = ?, weekly_minutes = ?, updated_at = ?
		WHERE id = ?`, p.Name, p.Headline, p.Experience, p.Years, p.WeeklyMinutes,
		p.UpdatedAt.UTC().Format(time.RFC3339), p.ID)
	if err != nil {
		return fmt.Errorf("update profile: %w", err)
	}
	return expectOne(res, "profile")
}

// Profile returns one profile.
func (s *Store) Profile(ctx context.Context, id int64) (learning.Profile, error) {
	p, err := scanProfile(s.db.QueryRowContext(ctx, `SELECT `+profileColumns+` FROM profiles WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return learning.Profile{}, fmt.Errorf("profile %d: %w", id, ErrNotFound)
	}
	return p, err
}

// Profiles returns all profiles, oldest first.
func (s *Store) Profiles(ctx context.Context) ([]learning.Profile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+profileColumns+` FROM profiles ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list profiles: %w", err)
	}
	defer rows.Close()
	var out []learning.Profile
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, fmt.Errorf("list profiles: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Why an evidence record was refused.
var ErrBadRetraction = errors.New("that record cannot be retracted")

const evidenceColumns = `id, profile_id, skill_id, skill_name, aspect, kind, level, ref, goal_id, retracts, note, created_at`

// AppendEvidence adds one record to a profile's log and returns its ID. The log
// is append-only: nothing in it is ever changed or removed afterwards, and the
// database refuses attempts to do so. A retraction names the record it cancels;
// its skill and aspect are copied from that record, which must belong to the
// same profile and must not itself be a retraction or already retracted.
func (s *Store) AppendEvidence(ctx context.Context, e learning.Evidence) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) (err error) {
		id, err = appendEvidence(ctx, tx, e)
		return err
	})
	return id, err
}

// AppendEvidenceBatch appends several records in one transaction: either all of
// them are written or none.
func (s *Store) AppendEvidenceBatch(ctx context.Context, records []learning.Evidence) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, e := range records {
			if _, err := appendEvidence(ctx, tx, e); err != nil {
				return err
			}
		}
		return nil
	})
}

func appendEvidence(ctx context.Context, tx *sql.Tx, e learning.Evidence) (int64, error) {
	if e.Kind == learning.Retraction {
		target, err := scanEvidence(tx.QueryRowContext(ctx,
			`SELECT `+evidenceColumns+` FROM evidence WHERE id = ? AND profile_id = ?`, e.Retracts, e.Profile))
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("record %d: %w", e.Retracts, ErrNotFound)
		}
		if err != nil {
			return 0, err
		}
		var already int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM evidence WHERE kind = 'retraction' AND retracts = ?`, e.Retracts).Scan(&already); err != nil {
			return 0, fmt.Errorf("check retraction: %w", err)
		}
		if target.Kind == learning.Retraction || already > 0 {
			return 0, ErrBadRetraction
		}
		e.Skill, e.Name, e.Aspect, e.Level = target.Skill, target.Name, target.Aspect, 0
	}
	if err := e.Validate(); err != nil {
		return 0, err
	}
	if _, err := profileExists(ctx, tx, e.Profile); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO evidence (profile_id, skill_id, skill_name, aspect, kind, level, ref, goal_id, retracts, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Profile, e.Skill, e.Name, e.Aspect, e.Kind, e.Level, e.Ref, e.Goal, e.Retracts, e.Note,
		e.At.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("append evidence: %w", err)
	}
	return res.LastInsertId()
}

func profileExists(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM profiles WHERE id = ?`, id).Scan(&n); err != nil {
		return false, err
	}
	if n == 0 {
		return false, fmt.Errorf("profile %d: %w", id, ErrNotFound)
	}
	return true, nil
}

func scanEvidence(row scanner) (learning.Evidence, error) {
	var e learning.Evidence
	var at string
	if err := row.Scan(&e.ID, &e.Profile, &e.Skill, &e.Name, &e.Aspect, &e.Kind, &e.Level, &e.Ref,
		&e.Goal, &e.Retracts, &e.Note, &at); err != nil {
		return learning.Evidence{}, err
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return learning.Evidence{}, fmt.Errorf("evidence %d: bad timestamp: %w", e.ID, err)
	}
	e.At = t
	return e, nil
}

// Evidence returns a profile's whole log in the order it was written, including
// retractions and the records they cancel.
func (s *Store) Evidence(ctx context.Context, profileID int64) ([]learning.Evidence, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+evidenceColumns+` FROM evidence WHERE profile_id = ? ORDER BY id`, profileID)
	if err != nil {
		return nil, fmt.Errorf("list evidence: %w", err)
	}
	defer rows.Close()
	var out []learning.Evidence
	for rows.Next() {
		e, err := scanEvidence(rows)
		if err != nil {
			return nil, fmt.Errorf("list evidence: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Competency folds a profile's evidence.
func (s *Store) Competency(ctx context.Context, profileID int64) (learning.Competency, error) {
	records, err := s.Evidence(ctx, profileID)
	if err != nil {
		return nil, err
	}
	return learning.Fold(records), nil
}
