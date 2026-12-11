package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
)

// ErrDefaultRuleSet means that the default Rule Set cannot be deleted while
// other Rule Sets exist.
var ErrDefaultRuleSet = errors.New("store: the default rule set cannot be deleted")

// ErrInvalidRuleSet means that a stored Rule Set does not load.
var ErrInvalidRuleSet = errors.New("store: the rule set does not load")

// StoredRuleSet is a saved Rule Set. Exactly one is the default, as long as any
// is saved.
type StoredRuleSet struct {
	ID        int64
	IsDefault bool
	RuleSet   *rulesv1.RuleSet
	// Name is set even when the document does not load.
	Name string
	// Err says why the document does not load. RuleSet is then nil. Only
	// ListRuleSets returns such an entry.
	Err error
	// LastViewed is when the user last marked the Rule Set as seen. It starts
	// at the time that the Rule Set was created. It is zero, which is never, for
	// a Rule Set that was created when no other was saved.
	LastViewed time.Time
}

// CreateRuleSet saves a new Rule Set. The first one becomes the default, and
// every Job is New for it, so that the Inbox does not start empty. It returns ErrDuplicate when the name is taken, without regard to case.
func (s *Store) CreateRuleSet(ctx context.Context, set *rulesv1.RuleSet) (StoredRuleSet, error) {
	doc, err := marshalRuleSet(set)
	if err != nil {
		return StoredRuleSet{}, err
	}
	// Stored times have whole seconds.
	now := time.Now().UTC().Truncate(time.Second)
	out := StoredRuleSet{RuleSet: set, Name: set.GetName()}
	var viewed string
	// One statement, so that two first Rule Sets cannot both be the first.
	err = s.conn.QueryRowContext(ctx,
		`INSERT INTO rule_sets (name, document, last_viewed_at, is_default)
		 SELECT ?, ?, CASE WHEN first THEN ? ELSE ? END, first
		 FROM (SELECT NOT EXISTS (SELECT 1 FROM rule_sets) AS first)
		 RETURNING id, is_default, last_viewed_at`,
		set.GetName(), doc, formatTime(time.Time{}), formatTime(now)).Scan(&out.ID, &out.IsDefault, &viewed)
	if err != nil {
		if isUniqueViolation(err) {
			return StoredRuleSet{}, ErrDuplicate
		}
		return StoredRuleSet{}, fmt.Errorf("create rule set: %w", err)
	}
	if out.LastViewed, err = parseTime(viewed); err != nil {
		return StoredRuleSet{}, err
	}
	return out, nil
}

// UpdateRuleSet replaces the document of a Rule Set. It returns ErrNotFound or
// ErrDuplicate.
func (s *Store) UpdateRuleSet(ctx context.Context, id int64, set *rulesv1.RuleSet) error {
	doc, err := marshalRuleSet(set)
	if err != nil {
		return err
	}
	res, err := s.conn.ExecContext(ctx,
		`UPDATE rule_sets SET name = ?, document = ? WHERE id = ?`, set.GetName(), doc, id)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrDuplicate
		}
		return fmt.Errorf("update rule set: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update rule set: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkRuleSetSeen moves the last viewed time of a Rule Set, or returns
// ErrNotFound.
func (s *Store) MarkRuleSetSeen(ctx context.Context, id int64, at time.Time) error {
	res, err := s.conn.ExecContext(ctx, `UPDATE rule_sets SET last_viewed_at = ? WHERE id = ?`, formatTime(at), id)
	if err != nil {
		return fmt.Errorf("mark rule set seen: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("mark rule set seen: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetRuleSet returns one Rule Set, ErrNotFound or ErrInvalidRuleSet.
func (s *Store) GetRuleSet(ctx context.Context, id int64) (StoredRuleSet, error) {
	return s.oneRuleSet(ctx, `WHERE id = ?`, id)
}

// GetDefaultRuleSet returns ErrNotFound when no Rule Set is saved.
func (s *Store) GetDefaultRuleSet(ctx context.Context) (StoredRuleSet, error) {
	return s.oneRuleSet(ctx, `WHERE is_default = 1`)
}

// ListRuleSets returns all Rule Sets by name. One that does not load has Err
// set, so that it does not hide the others.
func (s *Store) ListRuleSets(ctx context.Context) ([]StoredRuleSet, error) {
	return s.ruleSets(ctx, `ORDER BY name`)
}

// SetDefaultRuleSet makes one Rule Set the only default, or returns ErrNotFound
// and changes nothing.
func (s *Store) SetDefaultRuleSet(ctx context.Context, id int64) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin set default rule set: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// The old default is cleared first, because the index allows only one.
	if _, err := tx.ExecContext(ctx, `UPDATE rule_sets SET is_default = 0 WHERE is_default = 1`); err != nil {
		return fmt.Errorf("clear default rule set: %w", err)
	}
	res, err := tx.ExecContext(ctx, `UPDATE rule_sets SET is_default = 1 WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("set default rule set: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("set default rule set: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit set default rule set: %w", err)
	}
	return nil
}

// DeleteRuleSet removes a Rule Set. It returns ErrNotFound, or
// ErrDefaultRuleSet for the default while others exist.
func (s *Store) DeleteRuleSet(ctx context.Context, id int64) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete rule set: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var isDefault bool
	var count int
	err = tx.QueryRowContext(ctx,
		`SELECT is_default, (SELECT COUNT(*) FROM rule_sets) FROM rule_sets WHERE id = ?`, id).
		Scan(&isDefault, &count)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("delete rule set: %w", err)
	case isDefault && count > 1:
		return ErrDefaultRuleSet
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM rule_sets WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete rule set: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete rule set: %w", err)
	}
	return nil
}

func marshalRuleSet(set *rulesv1.RuleSet) (string, error) {
	if err := rules.Validate(set); err != nil {
		return "", fmt.Errorf("save rule set: %w", err)
	}
	doc, err := protojson.Marshal(set)
	if err != nil {
		return "", fmt.Errorf("encode rule set: %w", err)
	}
	return string(doc), nil
}

func (s *Store) oneRuleSet(ctx context.Context, clause string, args ...any) (StoredRuleSet, error) {
	all, err := s.ruleSets(ctx, clause, args...)
	if err != nil {
		return StoredRuleSet{}, err
	}
	if len(all) == 0 {
		return StoredRuleSet{}, ErrNotFound
	}
	if all[0].Err != nil {
		return StoredRuleSet{}, all[0].Err
	}
	return all[0], nil
}

// ruleSets does not load a document with a field that this build does not know.
// To drop it in silence could widen what the Rule Set keeps, and a later save
// would lose it.
func (s *Store) ruleSets(ctx context.Context, clause string, args ...any) ([]StoredRuleSet, error) {
	// clause is one of the constant clauses above, and its values are arguments.
	rows, err := s.conn.QueryContext(ctx,
		`SELECT id, name, is_default, document, last_viewed_at FROM rule_sets `+clause, args...) //nolint:gosec
	if err != nil {
		return nil, fmt.Errorf("rule sets: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []StoredRuleSet
	for rows.Next() {
		r := StoredRuleSet{RuleSet: &rulesv1.RuleSet{}}
		var doc, viewed string
		if err := rows.Scan(&r.ID, &r.Name, &r.IsDefault, &doc, &viewed); err != nil {
			return nil, fmt.Errorf("rule sets: %w", err)
		}
		if viewed != "" {
			if r.LastViewed, err = parseTime(viewed); err != nil {
				return nil, err
			}
		}
		if err := protojson.Unmarshal([]byte(doc), r.RuleSet); err != nil {
			r.RuleSet, r.Err = nil, fmt.Errorf("%w: %w", ErrInvalidRuleSet, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rule sets: %w", err)
	}
	return out, nil
}
