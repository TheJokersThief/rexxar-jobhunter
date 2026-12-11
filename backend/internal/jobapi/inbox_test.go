package jobapi_test

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
)

func TestListJobsNewWithoutARuleSet(t *testing.T) {
	db := openStore(t)
	c := &clock{now: day(10)}
	client := clockClient(t, db, c)
	acme := addCompany(t, db, "acme")
	addJob(t, db, acme, "old", 6, 0)
	addJob(t, db, acme, "fresh", 8, 0)
	ignored := addJob(t, db, acme, "ignored", 9, 0)
	if err := db.SetJobIgnored(t.Context(), ignored, true); err != nil {
		t.Fatal(err)
	}

	all := listReq(t, client, &jobv1.ListJobsRequest{})
	if all.GetNewCount() != 1 || all.GetTotalCount() != 2 || !all.GetJobs()[0].GetIsNew() || all.GetJobs()[1].GetIsNew() {
		t.Errorf("all = %v", all)
	}
	// The newest Job, also when it is ignored.
	if !all.GetListedTime().AsTime().Equal(day(9)) {
		t.Errorf("listed time = %v", all.GetListedTime().AsTime())
	}
	inbox := listReq(t, client, &jobv1.ListJobsRequest{NewOnly: true})
	if got := titles(inbox.GetJobs()); !slices.Equal(got, []string{"fresh"}) || inbox.GetTotalCount() != 1 {
		t.Errorf("inbox = %q, total %d", got, inbox.GetTotalCount())
	}
}

func TestListJobsNewFollowsTheSeenTime(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme := addCompany(t, db, "acme")
	addJob(t, db, acme, "before", 3, 0)
	addJob(t, db, acme, "after-1", 7, 0)
	addJob(t, db, acme, "after-2", 8, 0)
	id := saveSet(t, db, "mine")
	if err := db.MarkRuleSetSeen(t.Context(), id, day(5)); err != nil {
		t.Fatal(err)
	}

	page := listReq(t, client, &jobv1.ListJobsRequest{NewOnly: true, PageSize: 1})
	if page.GetTotalCount() != 2 || page.GetNewCount() != 2 || page.GetNextPageToken() == "" {
		t.Errorf("page = %v", page)
	}
	// The seen time is not part of the cached result.
	if err := db.MarkRuleSetSeen(t.Context(), id, day(9)); err != nil {
		t.Fatal(err)
	}
	if res := listReq(t, client, &jobv1.ListJobsRequest{NewOnly: true}); len(res.GetJobs()) != 0 || res.GetNewCount() != 0 {
		t.Errorf("after done = %v", res)
	}
}

func TestListJobsFirstRuleSetCountsExistingJobsAsNew(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme := addCompany(t, db, "acme")
	addJob(t, db, acme, "collected", 3, 0)
	inbox := func(id int64) []string {
		t.Helper()
		return titles(listReq(t, client, &jobv1.ListJobsRequest{
			NewOnly: true, RuleSet: &jobv1.ListJobsRequest_RuleSetId{RuleSetId: id},
		}).GetJobs())
	}

	first := saveSet(t, db, "first")
	if got := inbox(first); !slices.Equal(got, []string{"collected"}) {
		t.Errorf("first = %q", got)
	}
	second := saveSet(t, db, "second")
	if got := inbox(second); len(got) != 0 {
		t.Errorf("second = %q", got)
	}
	// With no Rule Set left, the next one is a first one again.
	for _, id := range []int64{second, first} {
		if err := db.DeleteRuleSet(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	if got := inbox(saveSet(t, db, "again")); !slices.Equal(got, []string{"collected"}) {
		t.Errorf("again = %q", got)
	}
}

// A Poll stamps its Jobs before it commits them.
func TestListJobsLaterCommitStaysNew(t *testing.T) {
	db := openStore(t)
	c := &clock{now: day(10)}
	client := clockClient(t, db, c)
	acme := addCompany(t, db, "acme")
	addJob(t, db, acme, "listed", 7, 0)
	id := saveSet(t, db, "mine")
	if err := db.MarkRuleSetSeen(t.Context(), id, day(5)); err != nil {
		t.Fatal(err)
	}
	listed := listReq(t, client, &jobv1.ListJobsRequest{NewOnly: true}).GetListedTime().AsTime()
	addJob(t, db, acme, "late", 9, 0)
	if err := db.MarkRuleSetSeen(t.Context(), id, listed); err != nil {
		t.Fatal(err)
	}
	res := listReq(t, client, &jobv1.ListJobsRequest{NewOnly: true})
	if got := titles(res.GetJobs()); !slices.Equal(got, []string{"late"}) {
		t.Errorf("new = %q", got)
	}
}

func TestListJobsStarredOnly(t *testing.T) {
	db := openStore(t)
	c := &clock{now: day(10)}
	client := clockClient(t, db, c)
	acme, other := addCompany(t, db, "acme"), addCompany(t, db, "other")
	first := addJob(t, db, acme, "first-star", 5, 0)
	closed := addJob(t, db, other, "closed", 4, 0)
	excluded := addJob(t, db, acme, "excluded", 3, 0)
	addJob(t, db, acme, "not-starred", 6, 0)
	if _, err := db.CloseMissingJobs(t.Context(), other, nil, day(9)); err != nil {
		t.Fatal(err)
	}
	for i, id := range []int64{first, closed, excluded} {
		c.now = day(10 + i)
		star(t, client, id, true)
	}
	// A star that is set again keeps its place.
	c.now = day(20)
	star(t, client, first, true)
	// A require Rule filters the list, but not the Shortlist.
	saveSet(t, db, "mine", &rulesv1.Rule{
		Kind:      rulesv1.RuleKind_RULE_KIND_EXCLUDE,
		Criterion: &rulesv1.Rule_Title{Title: &rulesv1.TitleCriterion{Values: []string{"excluded"}}},
	}, &rulesv1.Rule{
		Kind: rulesv1.RuleKind_RULE_KIND_WEIGHT, Weight: 5,
		Criterion: &rulesv1.Rule_Title{Title: &rulesv1.TitleCriterion{Values: []string{"closed"}}},
	})

	res := listReq(t, client, &jobv1.ListJobsRequest{StarredOnly: true, Sort: jobv1.JobSort_JOB_SORT_STARRED})
	if got := titles(res.GetJobs()); !slices.Equal(got, []string{"excluded", "closed", "first-star"}) {
		t.Errorf("newest star = %q", got)
	}
	if !res.GetJobs()[1].GetClosed() || !res.GetJobs()[1].GetStarred() || len(res.GetJobs()[1].GetMatches()) != 2 {
		t.Errorf("closed = %v", res.GetJobs()[1])
	}
	best := listReq(t, client, &jobv1.ListJobsRequest{StarredOnly: true})
	if got := titles(best.GetJobs()); !slices.Equal(got, []string{"closed", "first-star", "excluded"}) {
		t.Errorf("best = %q", got)
	}
	_, err := client.ListJobs(t.Context(), connect.NewRequest(&jobv1.ListJobsRequest{Sort: jobv1.JobSort_JOB_SORT_STARRED}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("sort by star without starred_only: %v", err)
	}
}
