package store

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
)

func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.Context(), t.TempDir()+"/rules.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func ruleSet(name string) *rulesv1.RuleSet {
	return &rulesv1.RuleSet{Name: name, SchemaVersion: 1, Rules: []*rulesv1.Rule{{
		Kind:      rulesv1.RuleKind_RULE_KIND_WEIGHT,
		Weight:    -2,
		Criterion: &rulesv1.Rule_Title{Title: &rulesv1.TitleCriterion{Values: []string{"go"}}},
	}}}
}

func wantDefault(t *testing.T, s *Store, id int64) {
	t.Helper()
	all, err := s.ListRuleSets(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var defaults []int64
	for _, r := range all {
		if r.IsDefault {
			defaults = append(defaults, r.ID)
		}
	}
	if len(defaults) != 1 || (id != 0 && defaults[0] != id) {
		t.Fatalf("defaults = %v, want one (%d)", defaults, id)
	}
}

func TestRuleSets(t *testing.T) {
	s := openStore(t)
	ctx := t.Context()
	if _, err := s.GetDefaultRuleSet(ctx); !errors.Is(err, ErrNotFound) {
		t.Fatalf("default of none = %v, want ErrNotFound", err)
	}

	first, err := s.CreateRuleSet(ctx, ruleSet("b"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateRuleSet(ctx, ruleSet("a"))
	if err != nil {
		t.Fatal(err)
	}
	if !first.IsDefault || second.IsDefault {
		t.Fatalf("defaults = %v, %v, want only the first", first.IsDefault, second.IsDefault)
	}
	got, err := s.GetRuleSet(ctx, first.ID)
	if err != nil || !proto.Equal(got.RuleSet, ruleSet("b")) {
		t.Fatalf("Get = %v, %v", got.RuleSet, err)
	}
	all, err := s.ListRuleSets(ctx)
	if err != nil || len(all) != 2 || all[0].ID != second.ID {
		t.Fatalf("List = %v, %v, want by name", all, err)
	}

	if _, err := s.CreateRuleSet(ctx, ruleSet("A")); !errors.Is(err, ErrDuplicate) {
		t.Errorf("same name = %v, want ErrDuplicate", err)
	}
	if err := s.UpdateRuleSet(ctx, second.ID, ruleSet("b")); !errors.Is(err, ErrDuplicate) {
		t.Errorf("rename to a taken name = %v, want ErrDuplicate", err)
	}
	if _, err := s.CreateRuleSet(ctx, ruleSet("")); err == nil {
		t.Error("invalid set was created")
	}
	if err := s.UpdateRuleSet(ctx, second.ID, ruleSet("")); err == nil {
		t.Error("invalid set was saved")
	}
	if err := s.UpdateRuleSet(ctx, second.ID, ruleSet("c")); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetRuleSet(ctx, second.ID)
	if err != nil || got.RuleSet.GetName() != "c" || got.IsDefault {
		t.Fatalf("after update = %v, %v", got, err)
	}

	if err := s.SetDefaultRuleSet(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	wantDefault(t, s, second.ID)
	if d, err := s.GetDefaultRuleSet(ctx); err != nil || d.ID != second.ID {
		t.Fatalf("default = %v, %v", d, err)
	}

	for name, err := range map[string]error{
		"set default": s.SetDefaultRuleSet(ctx, 999),
		"update":      s.UpdateRuleSet(ctx, 999, ruleSet("z")),
		"delete":      s.DeleteRuleSet(ctx, 999),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s of a missing set = %v, want ErrNotFound", name, err)
		}
	}
	// A failed change of the default keeps the old one.
	wantDefault(t, s, second.ID)

	if err := s.DeleteRuleSet(ctx, second.ID); !errors.Is(err, ErrDefaultRuleSet) {
		t.Fatalf("delete default = %v, want ErrDefaultRuleSet", err)
	}
	if err := s.DeleteRuleSet(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRuleSet(ctx, second.ID); err != nil {
		t.Fatalf("delete the last set: %v", err)
	}
}

func TestRuleSetDocumentWithUnknownFieldDoesNotLoad(t *testing.T) {
	s := openStore(t)
	r, err := s.CreateRuleSet(t.Context(), ruleSet("a"))
	if err != nil {
		t.Fatal(err)
	}
	// A field that is dropped in silence could widen what the Rule Set keeps.
	if _, err := s.conn.ExecContext(t.Context(),
		`UPDATE rule_sets SET document = json_set(document, '$.rules[0].onlyOnFridays', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetRuleSet(t.Context(), r.ID); err == nil {
		t.Error("Get = nil error, want an error")
	}
	if _, err := s.CreateRuleSet(t.Context(), ruleSet("b")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.conn.ExecContext(t.Context(),
		`UPDATE rule_sets SET document = '{}' WHERE name = 'b'`); err != nil {
		t.Fatal(err)
	}
	all, err := s.ListRuleSets(t.Context())
	if err != nil || len(all) != 2 {
		t.Fatalf("List = %v, %v, want both sets", all, err)
	}
	if all[0].ID != r.ID || all[0].Name != "a" || all[0].Err == nil || all[0].RuleSet != nil {
		t.Errorf("broken set = %+v, want its name and an error", all[0])
	}
	if all[1].Err != nil || all[1].RuleSet == nil {
		t.Errorf("other set = %+v, want it loaded", all[1])
	}
	// The user can still repair it.
	if err := s.UpdateRuleSet(t.Context(), r.ID, ruleSet("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetRuleSet(t.Context(), r.ID); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentDefaultChanges(t *testing.T) {
	s := openStore(t)
	var ids []int64
	for i := range 4 {
		r, err := s.CreateRuleSet(t.Context(), ruleSet(fmt.Sprint(i)))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			for i := range 25 {
				id := ids[(w+i)%len(ids)]
				// Another writer can delete it first.
				if err := s.SetDefaultRuleSet(t.Context(), id); err != nil && !errors.Is(err, ErrNotFound) {
					t.Errorf("set default: %v", err)
				}
				other := ids[(w+i+1)%len(ids)]
				// Another writer can make it the default, or delete it, first.
				err := s.DeleteRuleSet(t.Context(), other)
				if err != nil && !errors.Is(err, ErrDefaultRuleSet) && !errors.Is(err, ErrNotFound) {
					t.Errorf("delete: %v", err)
				}
				if _, err := s.CreateRuleSet(t.Context(), ruleSet(fmt.Sprintf("%d-%d", w, i))); err != nil {
					t.Errorf("create: %v", err)
				}
			}
		})
	}
	wg.Wait()
	wantDefault(t, s, 0)
}
