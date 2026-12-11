package rulesetapi_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"
	_ "modernc.org/sqlite"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	rulesetv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/ruleset/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/ruleset/v1/rulesetv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rulesetapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func newClient(t *testing.T) (rulesetv1connect.RuleSetServiceClient, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mux := http.NewServeMux()
	mux.Handle(rulesetapi.Handler(db))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return rulesetv1connect.NewRuleSetServiceClient(server.Client(), server.URL), path
}

func set(name string) *rulesv1.RuleSet {
	return &rulesv1.RuleSet{Name: name, SchemaVersion: 1}
}

func code(t *testing.T, err error, want connect.Code) {
	t.Helper()
	if got := connect.CodeOf(err); got != want {
		t.Errorf("code = %v (%v), want %v", got, err, want)
	}
}

func TestRuleSetLifecycle(t *testing.T) {
	client, _ := newClient(t)
	ctx := t.Context()
	create := func(name string) *rulesetv1.SavedRuleSet {
		t.Helper()
		res, err := client.CreateRuleSet(ctx, connect.NewRequest(&rulesetv1.CreateRuleSetRequest{RuleSet: set(name)}))
		if err != nil {
			t.Fatalf("CreateRuleSet: %v", err)
		}
		return res.Msg.GetRuleSet()
	}
	a, b := create("a"), create("b")
	// The first one was never seen, so every Job is New for it.
	if !a.GetIsDefault() || b.GetIsDefault() || a.GetLastViewedTime() != nil || b.GetLastViewedTime() == nil {
		t.Errorf("created = %v %v", a, b)
	}

	up, err := client.UpdateRuleSet(ctx, connect.NewRequest(&rulesetv1.UpdateRuleSetRequest{Id: b.GetId(), RuleSet: set("c")}))
	if err != nil || up.Msg.GetRuleSet().GetName() != "c" {
		t.Fatalf("UpdateRuleSet: %v %v", up, err)
	}
	got, err := client.GetRuleSet(ctx, connect.NewRequest(&rulesetv1.GetRuleSetRequest{Id: b.GetId()}))
	if err != nil || got.Msg.GetRuleSet().GetRuleSet().GetName() != "c" {
		t.Fatalf("GetRuleSet: %v %v", got, err)
	}
	_, err = client.DeleteRuleSet(ctx, connect.NewRequest(&rulesetv1.DeleteRuleSetRequest{Id: a.GetId()}))
	code(t, err, connect.CodeFailedPrecondition)
	if _, err := client.SetDefaultRuleSet(ctx, connect.NewRequest(&rulesetv1.SetDefaultRuleSetRequest{Id: b.GetId()})); err != nil {
		t.Fatal(err)
	}
	if _, err := client.DeleteRuleSet(ctx, connect.NewRequest(&rulesetv1.DeleteRuleSetRequest{Id: a.GetId()})); err != nil {
		t.Fatal(err)
	}
	seen, err := client.MarkRuleSetSeen(ctx, connect.NewRequest(&rulesetv1.MarkRuleSetSeenRequest{Id: b.GetId()}))
	if err != nil || seen.Msg.GetRuleSet().GetLastViewedTime() == nil {
		t.Fatalf("MarkRuleSetSeen: %v %v", seen, err)
	}
	never, err := client.MarkRuleSetSeen(ctx, connect.NewRequest(&rulesetv1.MarkRuleSetSeenRequest{
		Id: b.GetId(), Time: timestamppb.New(time.Time{}),
	}))
	if err != nil || never.Msg.GetRuleSet().GetLastViewedTime() != nil {
		t.Fatalf("never seen: %v %v", never, err)
	}
	seen, err = client.MarkRuleSetSeen(ctx, connect.NewRequest(&rulesetv1.MarkRuleSetSeenRequest{Id: b.GetId()}))
	if err != nil || !seen.Msg.GetPreviousViewedTime().AsTime().IsZero() {
		t.Fatalf("done after never seen: %v %v", seen, err)
	}
	// Undo puts the earlier time back.
	before := timestamppb.New(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	undone, err := client.MarkRuleSetSeen(ctx, connect.NewRequest(&rulesetv1.MarkRuleSetSeenRequest{Id: b.GetId(), Time: before}))
	if err != nil || !undone.Msg.GetRuleSet().GetLastViewedTime().AsTime().Equal(before.AsTime()) ||
		!undone.Msg.GetPreviousViewedTime().AsTime().Equal(seen.Msg.GetRuleSet().GetLastViewedTime().AsTime()) {
		t.Fatalf("undo: %v %v", undone, err)
	}
	// A time ahead of the server counts as now.
	ahead, err := client.MarkRuleSetSeen(ctx, connect.NewRequest(&rulesetv1.MarkRuleSetSeenRequest{
		Id: b.GetId(), Time: timestamppb.New(time.Now().Add(time.Hour)),
	}))
	if err != nil || ahead.Msg.GetRuleSet().GetLastViewedTime().AsTime().After(time.Now()) {
		t.Fatalf("ahead: %v %v", ahead, err)
	}
	_, err = client.MarkRuleSetSeen(ctx, connect.NewRequest(&rulesetv1.MarkRuleSetSeenRequest{
		Id: b.GetId(), Time: &timestamppb.Timestamp{Nanos: -1},
	}))
	code(t, err, connect.CodeInvalidArgument)

	list, err := client.ListRuleSets(ctx, connect.NewRequest(&rulesetv1.ListRuleSetsRequest{}))
	if err != nil || len(list.Msg.GetRuleSets()) != 1 || !list.Msg.GetRuleSets()[0].GetIsDefault() {
		t.Fatalf("ListRuleSets: %v %v", list, err)
	}
}

func TestRuleSetErrors(t *testing.T) {
	client, _ := newClient(t)
	ctx := t.Context()
	create := func(s *rulesv1.RuleSet) error {
		_, err := client.CreateRuleSet(ctx, connect.NewRequest(&rulesetv1.CreateRuleSetRequest{RuleSet: s}))
		return err
	}
	if err := create(set("a")); err != nil {
		t.Fatal(err)
	}
	code(t, create(set("A")), connect.CodeAlreadyExists)
	code(t, create(set("")), connect.CodeInvalidArgument)
	code(t, create(nil), connect.CodeInvalidArgument)
	_, err := client.UpdateRuleSet(ctx, connect.NewRequest(&rulesetv1.UpdateRuleSetRequest{Id: 9, RuleSet: set("z")}))
	code(t, err, connect.CodeNotFound)
	_, err = client.GetRuleSet(ctx, connect.NewRequest(&rulesetv1.GetRuleSetRequest{}))
	code(t, err, connect.CodeInvalidArgument)
	_, err = client.GetRuleSet(ctx, connect.NewRequest(&rulesetv1.GetRuleSetRequest{Id: 9}))
	code(t, err, connect.CodeNotFound)
	_, err = client.DeleteRuleSet(ctx, connect.NewRequest(&rulesetv1.DeleteRuleSetRequest{Id: 9}))
	code(t, err, connect.CodeNotFound)
	_, err = client.SetDefaultRuleSet(ctx, connect.NewRequest(&rulesetv1.SetDefaultRuleSetRequest{Id: 9}))
	code(t, err, connect.CodeNotFound)
	_, err = client.MarkRuleSetSeen(ctx, connect.NewRequest(&rulesetv1.MarkRuleSetSeenRequest{Id: 9}))
	code(t, err, connect.CodeNotFound)
}

func TestListRuleSetsSurfacesLoadErrors(t *testing.T) {
	client, path := newClient(t)
	ctx := t.Context()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	for name, doc := range map[string]string{"newer": `{"unknownField":1}`, "version": `{"name":"version","schemaVersion":9}`} {
		if _, err := raw.ExecContext(ctx, `INSERT INTO rule_sets (name, document) VALUES (?, ?)`, name, doc); err != nil {
			t.Fatal(err)
		}
	}
	list, err := client.ListRuleSets(ctx, connect.NewRequest(&rulesetv1.ListRuleSetsRequest{}))
	if err != nil || len(list.Msg.GetRuleSets()) != 2 {
		t.Fatalf("ListRuleSets: %v %v", list, err)
	}
	for _, r := range list.Msg.GetRuleSets() {
		if r.GetLoadError() == "" || r.GetRuleSet() != nil {
			t.Errorf("entry = %v", r)
		}
		_, err := client.GetRuleSet(ctx, connect.NewRequest(&rulesetv1.GetRuleSetRequest{Id: r.GetId()}))
		code(t, err, connect.CodeFailedPrecondition)
		_, err = client.SetDefaultRuleSet(ctx, connect.NewRequest(&rulesetv1.SetDefaultRuleSetRequest{Id: r.GetId()}))
		code(t, err, connect.CodeFailedPrecondition)
	}
}
