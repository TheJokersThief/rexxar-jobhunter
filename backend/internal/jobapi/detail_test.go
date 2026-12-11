package jobapi_test

import (
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestGetJobAndOverrides(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	ctx := t.Context()
	acme := addCompany(t, db, "acme")

	var id int64
	for i, title := range []string{"Engineer", "Senior Engineer"} {
		res, err := db.UpsertJob(ctx, acme, store.FetchedJob{
			ExternalID: "1", Payload: []byte(`{"id":1,"title":"` + title + `","location":{"name":"Cork"}}`),
		}, day(i+1))
		if err != nil {
			t.Fatal(err)
		}
		id = res.JobID
	}
	err := db.SaveNormalized(ctx, id, 1, "in", store.NormalizedJob{
		Title: "Senior Engineer", Description: "Build things", Markup: "## Build things", EmploymentType: "unknown",
		Candidates: []store.Candidate{{Dimension: "work_mode", Source: "keyword", Value: "remote"}},
		RedFlags:   []store.RedFlag{{ID: "f", Severity: "high", Reason: "why", Evidence: "text"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	get := func() *jobv1.GetJobResponse {
		t.Helper()
		res, err := client.GetJob(ctx, connect.NewRequest(&jobv1.GetJobRequest{Id: id}))
		if err != nil {
			t.Fatalf("GetJob: %v", err)
		}
		return res.Msg
	}
	category := func(res *jobv1.GetJobResponse, d rulesv1.CategoryDimension) string {
		for _, c := range res.GetCategories() {
			if c.GetDimension() == d {
				return c.GetValue() + "/" + c.GetSource()
			}
		}
		return ""
	}
	workMode := rulesv1.CategoryDimension_CATEGORY_DIMENSION_WORK_MODE
	maturity := rulesv1.CategoryDimension_CATEGORY_DIMENSION_MATURITY

	res := get()
	if res.GetDescription() != "## Build things" || res.GetIntroLines() != 0 || res.GetJob().GetTitle() != "Senior Engineer" {
		t.Errorf("job = %v", res)
	}
	if got := category(res, workMode); got != "remote/keyword" {
		t.Errorf("work mode = %q", got)
	}
	if got := category(res, maturity); got != "unknown/" {
		t.Errorf("maturity = %q", got)
	}
	flags := res.GetRedFlags()
	if len(flags) != 1 || flags[0].GetFlag().GetEvidence() != "text" || flags[0].GetSource() != "rule" || flags[0].GetDismissed() {
		t.Fatalf("flags = %v", flags)
	}
	snaps := res.GetSnapshots()
	if len(snaps) != 2 || len(snaps[0].GetChangedFields()) != 0 ||
		!slices.Equal(snaps[1].GetChangedFields(), []string{"title"}) ||
		!snaps[1].GetFetchedTime().AsTime().Equal(day(2).Truncate(time.Second)) {
		t.Errorf("snapshots = %v", snaps)
	}

	if _, err := client.SetJobWorkMode(ctx, connect.NewRequest(&jobv1.SetJobWorkModeRequest{Id: id, WorkMode: "hybrid"})); err != nil {
		t.Fatal(err)
	}
	if _, err := client.DismissRedFlag(ctx, connect.NewRequest(&jobv1.DismissRedFlagRequest{JobId: id, FlagId: "f"})); err != nil {
		t.Fatal(err)
	}
	res = get()
	if got := category(res, workMode); got != "hybrid/override" || res.GetJob().GetWorkMode() != "hybrid" {
		t.Errorf("work mode = %q", got)
	}
	if !res.GetRedFlags()[0].GetDismissed() || len(res.GetJob().GetRedFlags()) != 0 {
		t.Errorf("flag not dismissed: %v", res)
	}

	if _, err := client.UndismissRedFlag(ctx, connect.NewRequest(&jobv1.UndismissRedFlagRequest{JobId: id, FlagId: "f"})); err != nil {
		t.Fatal(err)
	}
	if _, err := client.SetJobWorkMode(ctx, connect.NewRequest(&jobv1.SetJobWorkModeRequest{Id: id})); err != nil {
		t.Fatal(err)
	}
	res = get()
	if res.GetRedFlags()[0].GetDismissed() || category(res, workMode) != "remote/keyword" {
		t.Errorf("not restored: %v", res)
	}

	if _, err := client.SetJobIgnored(ctx, connect.NewRequest(&jobv1.SetJobIgnoredRequest{Id: id, Ignored: true})); err != nil {
		t.Fatal(err)
	}
	if !get().GetJob().GetIgnored() || len(listReq(t, client, &jobv1.ListJobsRequest{}).GetJobs()) != 0 {
		t.Error("Job is not ignored")
	}
}

func TestJobRequestsAreValidated(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	ctx := t.Context()
	id := addJob(t, db, addCompany(t, db, "acme"), "a", 1, 0)

	_, getZero := client.GetJob(ctx, connect.NewRequest(&jobv1.GetJobRequest{}))
	_, getMissing := client.GetJob(ctx, connect.NewRequest(&jobv1.GetJobRequest{Id: 99}))
	_, ignore := client.SetJobIgnored(ctx, connect.NewRequest(&jobv1.SetJobIgnoredRequest{Id: 99}))
	_, mode := client.SetJobWorkMode(ctx, connect.NewRequest(&jobv1.SetJobWorkModeRequest{Id: id, WorkMode: "moon"}))
	_, blank := client.DismissRedFlag(ctx, connect.NewRequest(&jobv1.DismissRedFlagRequest{JobId: id}))
	_, noFlag := client.DismissRedFlag(ctx, connect.NewRequest(&jobv1.DismissRedFlagRequest{JobId: id, FlagId: "nope"}))
	_, undo := client.UndismissRedFlag(ctx, connect.NewRequest(&jobv1.UndismissRedFlagRequest{JobId: 99, FlagId: "f"}))
	for name, tc := range map[string]struct {
		err  error
		code connect.Code
	}{
		"get zero":     {getZero, connect.CodeInvalidArgument},
		"get missing":  {getMissing, connect.CodeNotFound},
		"ignore":       {ignore, connect.CodeNotFound},
		"work mode":    {mode, connect.CodeInvalidArgument},
		"blank flag":   {blank, connect.CodeInvalidArgument},
		"unknown flag": {noFlag, connect.CodeNotFound},
		"undismiss":    {undo, connect.CodeNotFound},
	} {
		if got := connect.CodeOf(tc.err); got != tc.code {
			t.Errorf("%s: code = %v (%v), want %v", name, got, tc.err, tc.code)
		}
	}
}
