package jobapi_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1/jobv1connect"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/jobapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func titleRule(kind rulesv1.RuleKind, weight int32, value string) *rulesv1.Rule {
	return &rulesv1.Rule{Kind: kind, Weight: weight, Criterion: &rulesv1.Rule_Title{
		Title: &rulesv1.TitleCriterion{Values: []string{value}},
	}}
}

func weight(w int32, value string) *rulesv1.Rule {
	return titleRule(rulesv1.RuleKind_RULE_KIND_WEIGHT, w, value)
}

func definition(rules ...*rulesv1.Rule) *jobv1.ListJobsRequest_Definition {
	return &jobv1.ListJobsRequest_Definition{Definition: &rulesv1.RuleSet{Rules: rules}}
}

func listReq(t *testing.T, c jobv1connect.JobServiceClient, req *jobv1.ListJobsRequest) *jobv1.ListJobsResponse {
	t.Helper()
	res, err := c.ListJobs(t.Context(), connect.NewRequest(req))
	if err != nil {
		t.Fatalf("ListJobs: %v", err)
	}
	return res.Msg
}

func saveSet(t *testing.T, db *store.Store, name string, rules ...*rulesv1.Rule) int64 {
	t.Helper()
	r, err := db.CreateRuleSet(t.Context(), &rulesv1.RuleSet{Name: name, SchemaVersion: 1, Rules: rules})
	if err != nil {
		t.Fatalf("CreateRuleSet: %v", err)
	}
	return r.ID
}

func TestListJobsScoresWithDefaultAndChosenRuleSet(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme := addCompany(t, db, "acme")
	addJob(t, db, acme, "go engineer", 1, 0)
	addJob(t, db, acme, "rust engineer", 2, 0)
	addJob(t, db, acme, "go manager", 3, 0)

	// No Rule Set is saved, so the newest comes first.
	res := listReq(t, client, &jobv1.ListJobsRequest{})
	if got := titles(res.GetJobs()); !slices.Equal(got, []string{"go manager", "rust engineer", "go engineer"}) {
		t.Errorf("no rule set: %q", got)
	}

	def := saveSet(t, db, "go", weight(5, "go"), titleRule(rulesv1.RuleKind_RULE_KIND_EXCLUDE, 0, "manager"))
	other := saveSet(t, db, "rust", weight(3, "rust"))

	res = listReq(t, client, &jobv1.ListJobsRequest{})
	if got := titles(res.GetJobs()); !slices.Equal(got, []string{"go engineer", "rust engineer"}) {
		t.Errorf("default: %q", got)
	}
	first := res.GetJobs()[0]
	if res.GetRuleSetId() != def || res.GetTotalCount() != 2 || first.GetScore() != 5 || len(first.GetMatches()) != 2 {
		t.Fatalf("default: %v", res)
	}
	if m := first.GetMatches()[0]; m.GetOutcome() != jobv1.RuleOutcome_RULE_OUTCOME_MATCHED || !m.GetApplied() || m.GetPoints() != 5 {
		t.Errorf("match = %v", m)
	}
	if m := first.GetMatches()[1]; m.GetOutcome() != jobv1.RuleOutcome_RULE_OUTCOME_NOT_MATCHED || m.GetApplied() || m.GetPoints() != 0 {
		t.Errorf("match = %v", m)
	}

	res = listReq(t, client, &jobv1.ListJobsRequest{RuleSet: &jobv1.ListJobsRequest_RuleSetId{RuleSetId: other}})
	if got := titles(res.GetJobs()); !slices.Equal(got, []string{"rust engineer", "go manager", "go engineer"}) {
		t.Errorf("chosen: %q", got)
	}

	res = listReq(t, client, &jobv1.ListJobsRequest{RuleSet: definition(weight(1, "manager"))})
	if got := titles(res.GetJobs()); got[0] != "go manager" || res.GetRuleSetId() != 0 {
		t.Errorf("inline: %q", got)
	}

	for sort, want := range map[jobv1.JobSort][]string{
		jobv1.JobSort_JOB_SORT_AGE:   {"rust engineer", "go engineer"},
		jobv1.JobSort_JOB_SORT_TITLE: {"go engineer", "rust engineer"},
	} {
		res = listReq(t, client, &jobv1.ListJobsRequest{Sort: sort})
		if got := titles(res.GetJobs()); !slices.Equal(got, want) {
			t.Errorf("%v: %q", sort, got)
		}
	}
}

func TestListJobsHideToggles(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme, off, gone := addCompany(t, db, "acme"), addCompany(t, db, "off"), addCompany(t, db, "gone")
	addJob(t, db, acme, "open", 4, 0)
	ignored := addJob(t, db, acme, "ignored", 3, 0)
	addJob(t, db, off, "disabled", 2, 0)
	addJob(t, db, gone, "closed", 1, 0)
	if err := db.SetJobIgnored(t.Context(), ignored, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCompanyEnabled(t.Context(), off, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CloseMissingJobs(t.Context(), gone, nil, day(5)); err != nil {
		t.Fatal(err)
	}

	if got := titles(listReq(t, client, &jobv1.ListJobsRequest{}).GetJobs()); !slices.Equal(got, []string{"open"}) {
		t.Errorf("hidden: %q", got)
	}
	res := listReq(t, client, &jobv1.ListJobsRequest{ShowClosed: true, ShowIgnored: true, ShowDisabledCompanies: true})
	jobs := res.GetJobs()
	if got := titles(jobs); !slices.Equal(got, []string{"open", "ignored", "disabled", "closed"}) {
		t.Fatalf("shown: %q", got)
	}
	if !jobs[1].GetIgnored() || !jobs[2].GetCompanyDisabled() || !jobs[3].GetClosed() || jobs[0].GetClosed() {
		t.Errorf("states: %v", jobs)
	}
}

type clock struct{ now time.Time }

func clockClient(t *testing.T, db *store.Store, c *clock) jobv1connect.JobServiceClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(jobapi.Handler(db, jobapi.WithClock(func() time.Time { return c.now })))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return jobv1connect.NewJobServiceClient(server.Client(), server.URL)
}

// An age Rule shows whether a page was computed again: the clock moves past the
// age of every Job between the two pages.
func TestListJobsSecondPageComesFromCache(t *testing.T) {
	db := openStore(t)
	c := &clock{now: day(5)}
	client := clockClient(t, db, c)
	acme := addCompany(t, db, "acme")
	addJob(t, db, acme, "a", 4, 0)
	addJob(t, db, acme, "b", 3, 0)
	req := &jobv1.ListJobsRequest{PageSize: 1, RuleSet: definition(&rulesv1.Rule{
		Kind:      rulesv1.RuleKind_RULE_KIND_REQUIRE,
		Criterion: &rulesv1.Rule_Age{Age: &rulesv1.AgeCriterion{MaxDays: 2}},
	})}

	first := listReq(t, client, req)
	if got := titles(first.GetJobs()); !slices.Equal(got, []string{"a"}) || first.GetNextPageToken() == "" {
		t.Fatalf("first page: %v", first)
	}
	c.now = c.now.Add(5 * time.Minute)
	req.PageToken = first.GetNextPageToken()
	if got := titles(listReq(t, client, req).GetJobs()); !slices.Equal(got, []string{"b"}) {
		t.Errorf("second page was not cached: %q", got)
	}

	// The entry expires, so ages do not stay frozen.
	c.now = c.now.Add(48 * time.Hour)
	if got := listReq(t, client, req).GetTotalCount(); got != 0 {
		t.Errorf("total = %d after expiry", got)
	}
}

func TestListJobsCacheInvalidation(t *testing.T) {
	db := openStore(t)
	client := clockClient(t, db, &clock{now: day(9)})
	acme := addCompany(t, db, "acme")
	a := addJob(t, db, acme, "a", 3, 0)
	addJob(t, db, acme, "b", 2, 0)
	set := saveSet(t, db, "s", weight(1, "b"))
	got := func() []string {
		t.Helper()
		return titles(listReq(t, client, &jobv1.ListJobsRequest{}).GetJobs())
	}
	check := func(what string, want ...string) {
		t.Helper()
		if g := got(); !slices.Equal(g, want) {
			t.Errorf("%s: %q, want %q", what, g, want)
		}
	}
	check("start", "b", "a")

	err := db.UpdateRuleSet(t.Context(), set, &rulesv1.RuleSet{
		Name: "s", SchemaVersion: 1, Rules: []*rulesv1.Rule{weight(1, "a")},
	})
	if err != nil {
		t.Fatal(err)
	}
	check("rule change", "a", "b")

	addJob(t, db, acme, "c", 4, 0)
	check("new Job", "a", "c", "b")

	if err := db.SetJobIgnored(t.Context(), a, true); err != nil {
		t.Fatal(err)
	}
	check("Override", "c", "b")

	if err := db.SetCompanyEnabled(t.Context(), acme, false); err != nil {
		t.Fatal(err)
	}
	check("disabled Company")
}

func TestListJobsNewBadge(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme := addCompany(t, db, "acme")
	set := saveSet(t, db, "s")
	addJob(t, db, acme, "old", 1, 0)
	if err := db.MarkRuleSetSeen(t.Context(), set, day(2)); err != nil {
		t.Fatal(err)
	}
	addJob(t, db, acme, "fresh", 3, 0)

	jobs := listReq(t, client, &jobv1.ListJobsRequest{}).GetJobs()
	if len(jobs) != 2 || !jobs[0].GetIsNew() || jobs[1].GetIsNew() {
		t.Errorf("jobs = %v", jobs)
	}
	for _, j := range listReq(t, client, &jobv1.ListJobsRequest{RuleSet: definition()}).GetJobs() {
		if j.GetIsNew() {
			t.Errorf("an unsaved Rule Set has no badge: %v", j)
		}
	}
}

func TestListJobsValidation(t *testing.T) {
	client := newClient(t, openStore(t))
	long := strings.Repeat("x", 201)
	many := make([]*rulesv1.Rule, 51)
	for i := range many {
		many[i] = weight(1, "a")
	}
	for name, tc := range map[string]struct {
		req  *jobv1.ListJobsRequest
		code connect.Code
	}{
		"zero id":        {&jobv1.ListJobsRequest{RuleSet: &jobv1.ListJobsRequest_RuleSetId{}}, connect.CodeInvalidArgument},
		"unknown id":     {&jobv1.ListJobsRequest{RuleSet: &jobv1.ListJobsRequest_RuleSetId{RuleSetId: 9}}, connect.CodeNotFound},
		"unknown sort":   {&jobv1.ListJobsRequest{Sort: 99}, connect.CodeInvalidArgument},
		"empty rule":     {&jobv1.ListJobsRequest{RuleSet: definition(&rulesv1.Rule{})}, connect.CodeInvalidArgument},
		"too many rules": {&jobv1.ListJobsRequest{RuleSet: definition(many...)}, connect.CodeInvalidArgument},
		"long value":     {&jobv1.ListJobsRequest{RuleSet: definition(weight(1, long))}, connect.CodeInvalidArgument},
		"huge request": {&jobv1.ListJobsRequest{RuleSet: definition(weight(1, strings.Repeat("x", 1<<20)))},
			connect.CodeResourceExhausted},
	} {
		_, err := client.ListJobs(t.Context(), connect.NewRequest(tc.req))
		if got := connect.CodeOf(err); got != tc.code {
			t.Errorf("%s: code = %v (%v), want %v", name, got, err, tc.code)
		}
	}
}
