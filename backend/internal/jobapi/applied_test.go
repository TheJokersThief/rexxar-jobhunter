package jobapi_test

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1/jobv1connect"
)

func apply(t *testing.T, c jobv1connect.JobServiceClient, id int64, applied bool) {
	t.Helper()
	if _, err := c.SetJobApplied(t.Context(), connect.NewRequest(&jobv1.SetJobAppliedRequest{Id: id, Applied: applied})); err != nil {
		t.Fatalf("SetJobApplied: %v", err)
	}
}

func TestAppliedLeavesInboxAndShortlist(t *testing.T) {
	db := openStore(t)
	c := &clock{now: day(10)}
	client := clockClient(t, db, c)
	acme := addCompany(t, db, "acme")
	a := addJob(t, db, acme, "a", 9, 0)
	b := addJob(t, db, acme, "b", 9, 0)
	star(t, client, a, true)
	star(t, client, b, true)

	before := listReq(t, client, &jobv1.ListJobsRequest{NewOnly: true})
	apply(t, client, a, true)
	after := listReq(t, client, &jobv1.ListJobsRequest{NewOnly: true})
	if got := titles(after.GetJobs()); !slices.Equal(got, []string{"b"}) {
		t.Errorf("inbox = %q", got)
	}
	if after.GetNewCount() != before.GetNewCount()-1 {
		t.Errorf("new_count %d -> %d", before.GetNewCount(), after.GetNewCount())
	}
	if got := titles(listReq(t, client, &jobv1.ListJobsRequest{StarredOnly: true}).GetJobs()); !slices.Equal(got, []string{"b"}) {
		t.Errorf("shortlist = %q", got)
	}
	all := listReq(t, client, &jobv1.ListJobsRequest{})
	if all.GetNewCount() != 1 {
		t.Errorf("new_count of all = %d", all.GetNewCount())
	}
	var seen bool
	for _, j := range all.GetJobs() {
		if j.GetId() == a {
			seen = j.GetApplied() && !j.GetIsNew()
		}
	}
	if !seen {
		t.Error("Applied Job is missing from All Jobs or has no flag")
	}
}

func TestAppliedOnlyShowsClosedNewestFirst(t *testing.T) {
	db := openStore(t)
	c := &clock{now: day(10)}
	client := clockClient(t, db, c)
	acme, other := addCompany(t, db, "acme"), addCompany(t, db, "other")
	first := addJob(t, db, acme, "first", 5, 0)
	closed := addJob(t, db, other, "closed", 4, 0)
	addJob(t, db, acme, "plain", 6, 0)
	if _, err := db.CloseMissingJobs(t.Context(), other, nil, day(9)); err != nil {
		t.Fatal(err)
	}
	apply(t, client, first, true)
	c.now = day(11)
	apply(t, client, closed, true)

	res := listReq(t, client, &jobv1.ListJobsRequest{AppliedOnly: true, Sort: jobv1.JobSort_JOB_SORT_APPLIED})
	if got := titles(res.GetJobs()); !slices.Equal(got, []string{"closed", "first"}) {
		t.Errorf("applied = %q", got)
	}
	if !res.GetJobs()[0].GetClosed() {
		t.Error("closed Applied Job is not marked closed")
	}
	// The mode is in the cache key: Applied Jobs do not leak into other modes.
	if got := titles(listReq(t, client, &jobv1.ListJobsRequest{StarredOnly: true}).GetJobs()); len(got) != 0 {
		t.Errorf("shortlist = %q", got)
	}
	apply(t, client, closed, false)
	if got := titles(listReq(t, client, &jobv1.ListJobsRequest{AppliedOnly: true}).GetJobs()); !slices.Equal(got, []string{"first"}) {
		t.Errorf("after unmark = %q", got)
	}
}

func TestSortAppliedNeedsAppliedOnly(t *testing.T) {
	client := clockClient(t, openStore(t), &clock{now: day(10)})
	_, err := client.ListJobs(t.Context(), connect.NewRequest(&jobv1.ListJobsRequest{Sort: jobv1.JobSort_JOB_SORT_APPLIED}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("sort by applied without applied_only: %v", err)
	}
}

func TestSetJobAppliedUnknownJob(t *testing.T) {
	client := clockClient(t, openStore(t), &clock{now: day(10)})
	_, err := client.SetJobApplied(t.Context(), connect.NewRequest(&jobv1.SetJobAppliedRequest{Id: 999, Applied: true}))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("unknown Job: %v", err)
	}
}
