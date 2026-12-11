package normalize_test

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/categorise"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// A list change must raise Version, so that stored Jobs are normalized again.
// When this fails, raise Version and record the new hash.
func TestListChangeRaisesVersion(t *testing.T) {
	const wantVersion, wantHash = 5, "c1ecff032f3d14c721266c765cdc083972eea2d87ec802914878dde4a220355f"
	workMode, redFlags := categorise.Lists()
	sum := sha256.Sum256(slices.Concat(workMode, redFlags))
	if got := hex.EncodeToString(sum[:]); normalize.Version != wantVersion || got != wantHash {
		t.Errorf("version %d, list hash %s", normalize.Version, got)
	}
}

func TestHandleStoresCandidatesAndEvidence(t *testing.T) {
	e := newEnv(t)
	res := e.upsert(`{"title":"Ninja","location":{"name":"Remote"},"content":"We offer a competitive salary."}`)
	e.handle(res.SnapshotID)

	got, err := e.s.JobCandidates(t.Context(), res.JobID)
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.Candidate{{Dimension: "work_mode", Source: "keyword", Value: "remote"}}; !slices.Equal(got, want) {
		t.Errorf("candidates = %+v", got)
	}
	flags, err := e.s.JobRedFlags(t.Context(), res.JobID)
	if err != nil {
		t.Fatal(err)
	}
	if len(flags) != 2 || flags[0].ID != "competitive-salary" || flags[0].Evidence != "We offer a competitive salary." ||
		flags[1].ID != "hype-title" || flags[1].Evidence != "Ninja" {
		t.Errorf("flags = %+v", flags)
	}

	// The late salary removes the flag.
	detail := `{"pay_input_ranges":[{"min_cents":100000,"max_cents":200000,"currency_type":"USD"}]}`
	if err := e.s.SaveJobDetail(t.Context(), res.JobID, "u1", []byte(detail), e.now); err != nil {
		t.Fatal(err)
	}
	e.handle(res.SnapshotID)
	flags, err = e.s.JobRedFlags(t.Context(), res.JobID)
	if err != nil || len(flags) != 1 || flags[0].ID != "hype-title" {
		t.Errorf("flags after detail = %+v, %v", flags, err)
	}
}

func TestATSCandidates(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    store.ATSKind
		payload string
		want    []store.Candidate
	}{
		{"lever", store.Lever, `{"workplaceType":"on-site","categories":{"commitment":"Full-time"}}`, []store.Candidate{
			{Dimension: "employment_type", Source: "ats", Value: "full_time"},
			{Dimension: "work_mode", Source: "ats", Value: "onsite"},
		}},
		{"lever unspecified", store.Lever, `{"workplaceType":"unspecified"}`, nil},
		{"ashby", store.Ashby, `{"workplaceType":"Hybrid","isRemote":true,"employmentType":"Contract"}`, []store.Candidate{
			{Dimension: "employment_type", Source: "ats", Value: "contract"},
			{Dimension: "work_mode", Source: "ats", Value: "hybrid"},
		}},
		{"ashby isRemote", store.Ashby, `{"workplaceType":null,"isRemote":true}`, []store.Candidate{
			{Dimension: "work_mode", Source: "ats", Value: "remote"},
		}},
		{"ashby not remote", store.Ashby, `{"isRemote":false}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c, err := e.s.CreateCompany(t.Context(), store.NewCompany{Name: "B", ATSKind: tc.kind, Slug: "b"})
			if err != nil {
				t.Fatal(err)
			}
			e.cid = c.ID
			res := e.upsert(tc.payload)
			e.handle(res.SnapshotID)
			got, err := e.s.JobCandidates(t.Context(), res.JobID)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("candidates = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestDismissedRedFlagSurvivesRerun(t *testing.T) {
	e := newEnv(t)
	res := e.upsert(`{"title":"Ninja"}`)
	e.handle(res.SnapshotID)
	if err := e.s.DismissRedFlag(t.Context(), res.JobID, "hype-title"); err != nil {
		t.Fatal(err)
	}
	if err := e.s.SetJobWorkModeOverride(t.Context(), res.JobID, "onsite"); err != nil {
		t.Fatal(err)
	}
	if err := e.s.SaveNormalized(t.Context(), res.JobID, 1, "old", store.NormalizedJob{}); err != nil {
		t.Fatal(err)
	}
	e.handle(res.SnapshotID)

	jobs, err := e.s.JobsByID(t.Context(), []int64{res.JobID})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs = %+v, %v", jobs, err)
	}
	if len(jobs[0].RedFlags) != 0 || jobs[0].WorkMode != "onsite" {
		t.Errorf("job = %+v", jobs[0])
	}
	o, err := e.s.GetJobOverrides(t.Context(), res.JobID)
	if err != nil || o.WorkMode != "onsite" || !slices.Equal(o.DismissedRedFlags, []string{"hype-title"}) {
		t.Errorf("overrides = %+v, %v", o, err)
	}
}

func TestQueueStaleOnlyStaleJobsOnce(t *testing.T) {
	e := newEnv(t)
	add := func(id string, version int) store.UpsertResult {
		res, err := e.s.UpsertJob(t.Context(), e.cid, store.FetchedJob{ExternalID: id, Payload: []byte(`{"title":"` + id + `"}`)}, e.now)
		if err != nil {
			t.Fatal(err)
		}
		// Take the item that the upsert queued.
		item, err := e.s.ClaimWorkItem(t.Context(), []string{"normalize"}, e.now, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.s.CompleteWorkItem(t.Context(), item.ID); err != nil {
			t.Fatal(err)
		}
		if err := e.s.SaveNormalized(t.Context(), res.JobID, version, "x", store.NormalizedJob{}); err != nil {
			t.Fatal(err)
		}
		return res
	}
	add("current", normalize.Version)
	stale := add("stale", normalize.Version-1)

	for _, want := range []int{1, 0} {
		n, err := normalize.QueueStale(t.Context(), e.s, 0, e.now)
		if err != nil || n != want {
			t.Fatalf("queued %d, %v; want %d", n, err, want)
		}
	}
	if n, err := normalize.QueueStale(t.Context(), e.s, e.cid+1, e.now); err != nil || n != 0 {
		t.Fatalf("other company: %d, %v", n, err)
	}
	item, err := e.s.ClaimWorkItem(t.Context(), []string{"normalize"}, e.now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.n.Handle(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	if got := e.get(stale.JobID); got.Title != "stale" {
		t.Errorf("title = %q", got.Title)
	}
}

// A dead item holds its dedupe key, and must not block the run of new rules.
func TestQueueStaleRevivesDeadItem(t *testing.T) {
	e := newEnv(t)
	e.upsert(`{"title":"A"}`)
	for {
		item, err := e.s.ClaimWorkItem(t.Context(), []string{"normalize"}, e.now, 0)
		if err != nil {
			t.Fatal(err)
		}
		dead, err := e.s.FailWorkItem(t.Context(), item.ID, "boom", e.now)
		if err != nil {
			t.Fatal(err)
		}
		if dead {
			break
		}
	}
	if n, err := normalize.QueueStale(t.Context(), e.s, 0, e.now); err != nil || n != 1 {
		t.Fatalf("queued %d, %v", n, err)
	}
	if _, err := e.s.ClaimWorkItem(t.Context(), []string{"normalize"}, e.now, 0); err != nil {
		t.Fatal(err)
	}
}

// Stored Jobs got "no salary range" as a warning. The next run makes it a note.
func TestStoredSalaryWarningBecomesANote(t *testing.T) {
	e := newEnv(t)
	res := e.upsert(`{"title":"E","content":"We offer a competitive salary."}`)
	e.handle(res.SnapshotID)
	old := store.NormalizedJob{RedFlags: []store.RedFlag{{ID: "competitive-salary", Severity: "warn", Reason: "r"}}}
	if err := e.s.SaveNormalized(t.Context(), res.JobID, 3, "old", old); err != nil {
		t.Fatal(err)
	}
	e.handle(res.SnapshotID)
	flags, err := e.s.JobRedFlags(t.Context(), res.JobID)
	if err != nil || len(flags) != 1 || flags[0].Severity != "info" || normalize.Version <= 3 {
		t.Errorf("flags = %+v, version %d, %v", flags, normalize.Version, err)
	}
}
