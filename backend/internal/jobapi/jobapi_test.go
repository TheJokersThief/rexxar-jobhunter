package jobapi_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1/jobv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/jobapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newClient(t *testing.T, db *store.Store) jobv1connect.JobServiceClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(jobapi.Handler(db))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return jobv1connect.NewJobServiceClient(server.Client(), server.URL)
}

func list(t *testing.T, c jobv1connect.JobServiceClient, size int32, token string) *jobv1.ListJobsResponse {
	t.Helper()
	res, err := c.ListJobs(t.Context(), connect.NewRequest(&jobv1.ListJobsRequest{PageSize: size, PageToken: token}))
	if err != nil {
		t.Fatalf("ListJobs: %v", err)
	}
	return res.Msg
}

func titles(jobs []*jobv1.Job) []string {
	out := []string{}
	for _, j := range jobs {
		out = append(out, j.GetTitle())
	}
	return out
}

func day(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }

// addJob stores a Job first seen on day seen. created 0 means that the board
// gave no creation time.
func addJob(t *testing.T, db *store.Store, companyID int64, title string, seen, created int, locations ...string) int64 {
	t.Helper()
	res, err := db.UpsertJob(t.Context(), companyID,
		store.FetchedJob{ExternalID: title, URL: "https://x/" + title, Payload: []byte(`{}`)}, day(seen))
	if err != nil {
		t.Fatalf("UpsertJob: %v", err)
	}
	n := store.NormalizedJob{Title: title, EmploymentType: "unknown"}
	if created != 0 {
		c := day(created)
		n.BoardCreatedAt = &c
	}
	for _, l := range locations {
		n.Locations = append(n.Locations, store.Location{Raw: l})
	}
	if err := db.SaveNormalized(t.Context(), res.JobID, 1, "in", n); err != nil {
		t.Fatalf("SaveNormalized: %v", err)
	}
	return res.JobID
}

func addCompany(t *testing.T, db *store.Store, name string) int64 {
	t.Helper()
	c, err := db.CreateCompany(t.Context(), store.NewCompany{Name: name, ATSKind: store.Greenhouse, Slug: name})
	if err != nil {
		t.Fatalf("CreateCompany: %v", err)
	}
	return c.ID
}

func TestListJobsOrderAndPages(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme := addCompany(t, db, "acme")

	addJob(t, db, acme, "b-seen-5", 5, 0, "Dublin", "Remote")
	addJob(t, db, acme, "c-created-3", 9, 3)
	addJob(t, db, acme, "a-created-7", 1, 7, "Cork")
	// The same age as b-seen-5, so the higher id comes first.
	addJob(t, db, acme, "d-created-5", 6, 5)
	want := []string{"a-created-7", "d-created-5", "b-seen-5", "c-created-3"}

	all := list(t, client, 0, "")
	if got := titles(all.GetJobs()); !slices.Equal(got, want) {
		t.Errorf("titles = %q, want %q", got, want)
	}
	if all.GetNextPageToken() != "" {
		t.Errorf("next page token = %q, want none", all.GetNextPageToken())
	}

	var got []string
	token, pages := "", 0
	for {
		// A page size of 2 ends exactly at the last Job.
		res := list(t, client, 2, token)
		got = append(got, titles(res.GetJobs())...)
		pages++
		if token = res.GetNextPageToken(); token == "" || pages > 5 {
			break
		}
	}
	if !slices.Equal(got, want) || pages != 2 {
		t.Errorf("paged titles = %q in %d pages", got, pages)
	}

	// Locations must not count against the page size.
	one := list(t, client, 3, "").GetJobs()
	if len(one) != 3 || !slices.Equal(one[2].GetLocations(), []string{"Dublin", "Remote"}) {
		t.Errorf("jobs = %v", one)
	}
}

func TestListJobsFields(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme := addCompany(t, db, "acme")
	id := addJob(t, db, acme, "plain", 4, 0)
	lo, hi, created := int64(10), int64(20), day(2)
	paid := addJob(t, db, acme, "paid", 4, 0)
	err := db.SaveNormalized(t.Context(), paid, 1, "in2", store.NormalizedJob{
		Title: "paid", Department: "Eng", Description: "secret", SalaryMin: &lo, SalaryMax: &hi,
		SalaryCurrency: "EUR", EmploymentType: "full_time", BoardCreatedAt: &created,
	})
	if err != nil {
		t.Fatalf("SaveNormalized: %v", err)
	}

	jobs := list(t, client, 0, "").GetJobs()
	if len(jobs) != 2 {
		t.Fatalf("jobs = %v", jobs)
	}
	plain, full := jobs[0], jobs[1]
	if plain.GetId() != id || plain.SalaryMin != nil || plain.SalaryMax != nil || len(plain.GetLocations()) != 0 ||
		!plain.GetAgeBasisTime().AsTime().Equal(day(4)) {
		t.Errorf("plain = %v", plain)
	}
	if full.GetCompanyId() != acme || full.GetCompanyName() != "acme" || full.GetUrl() != "https://x/paid" ||
		full.GetDepartment() != "Eng" || full.GetSalaryMin() != 10 || full.GetSalaryMax() != 20 ||
		full.GetSalaryCurrency() != "EUR" || full.GetEmploymentType() != "full_time" ||
		!full.GetFirstSeenTime().AsTime().Equal(day(4)) || !full.GetAgeBasisTime().AsTime().Equal(day(2)) {
		t.Errorf("paid = %v", full)
	}
}

func TestListJobsHidesIgnoredAndClosed(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme, other := addCompany(t, db, "acme"), addCompany(t, db, "other")
	addJob(t, db, acme, "open", 1, 0)
	ignored := addJob(t, db, acme, "ignored", 2, 0)
	shown := addJob(t, db, acme, "shown-again", 3, 0)
	addJob(t, db, other, "closed", 4, 0)

	if err := db.SetJobIgnored(t.Context(), ignored, true); err != nil {
		t.Fatalf("SetJobIgnored: %v", err)
	}
	// An override row that does not ignore the Job must not hide it.
	if err := db.SetJobWorkModeOverride(t.Context(), shown, "remote"); err != nil {
		t.Fatalf("SetJobWorkModeOverride: %v", err)
	}
	if _, err := db.CloseMissingJobs(t.Context(), other, nil, day(5)); err != nil {
		t.Fatalf("CloseMissingJobs: %v", err)
	}

	if got, want := titles(list(t, client, 0, "").GetJobs()), []string{"shown-again", "open"}; !slices.Equal(got, want) {
		t.Errorf("titles = %q, want %q", got, want)
	}
}

func TestListJobsPageSize(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme := addCompany(t, db, "acme")
	for i := range 201 {
		addJob(t, db, acme, fmt.Sprint(i), 1, 0)
	}
	for size, want := range map[int32]int{0: 50, 1: 1, 200: 200, 1000: 200} {
		res := list(t, client, size, "")
		if len(res.GetJobs()) != want || res.GetNextPageToken() == "" {
			t.Errorf("size %d: %d jobs, token %q", size, len(res.GetJobs()), res.GetNextPageToken())
		}
	}
}

func TestListJobsInvalidRequest(t *testing.T) {
	client := newClient(t, openStore(t))
	for name, req := range map[string]*jobv1.ListJobsRequest{
		"not base64":      {PageToken: "!!!"},
		"not a number":    {PageToken: "YWJj"},                        // abc
		"negative offset": {PageToken: "LTE"},                         // -1
		"too large":       {PageToken: "OTk5OTk5OTk5OTk5OTk5OTk5OTk"}, //nolint:gosec // A page token is not a credential.
		"negative size":   {PageSize: -1},
	} {
		_, err := client.ListJobs(t.Context(), connect.NewRequest(req))
		if code := connect.CodeOf(err); code != connect.CodeInvalidArgument {
			t.Errorf("%s: code = %v (%v), want invalid_argument", name, code, err)
		}
	}
}

func TestListJobsWorkModeAndRedFlags(t *testing.T) {
	db := openStore(t)
	c, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "Acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	id := addJob(t, db, c.ID, "Engineer", 1, 0)
	err = db.SaveNormalized(t.Context(), id, 1, "x", store.NormalizedJob{
		Title:      "Engineer",
		Candidates: []store.Candidate{{Dimension: "work_mode", Source: "keyword", Value: "remote"}},
		RedFlags:   []store.RedFlag{{ID: "f", Severity: "high", Reason: "why", Evidence: "text"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	jobs := list(t, newClient(t, db), 0, "").GetJobs()
	if len(jobs) != 1 || jobs[0].GetWorkMode() != "remote" || len(jobs[0].GetRedFlags()) != 1 {
		t.Fatalf("jobs = %v", jobs)
	}
	if f := jobs[0].GetRedFlags()[0]; f.GetId() != "f" || f.GetSeverity() != "high" || f.GetReason() != "why" || f.GetEvidence() != "text" {
		t.Errorf("flag = %v", f)
	}
}

func TestRerunNormalizer(t *testing.T) {
	db := openStore(t)
	c, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "Acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	addJob(t, db, c.ID, "Engineer", 1, 0)
	client := newClient(t, db)
	rerun := func(companyID int64) int32 {
		t.Helper()
		res, err := client.RerunNormalizer(t.Context(), connect.NewRequest(&jobv1.RerunNormalizerRequest{CompanyId: companyID}))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg.GetQueued()
	}
	// The item that the new Snapshot queued is still waiting, so nothing is added.
	if got := rerun(0); got != 0 {
		t.Errorf("queued = %d with an item waiting", got)
	}
	item, err := db.ClaimWorkItem(t.Context(), []string{"normalize"}, time.Now(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteWorkItem(t.Context(), item.ID); err != nil {
		t.Fatal(err)
	}
	if got := rerun(c.ID + 1); got != 0 {
		t.Errorf("queued = %d for another Company", got)
	}
	if got := rerun(c.ID); got != 1 {
		t.Errorf("queued = %d", got)
	}
}
