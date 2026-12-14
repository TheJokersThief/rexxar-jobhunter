package store

import (
	"strconv"
	"testing"
	"time"
)

func countKind(t *testing.T, s *Store, kind string) int {
	t.Helper()
	var n int
	if err := s.conn.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM work_items WHERE kind = ?", kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestApplyPollCreatesRepeatsAndCloses(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	a := FetchedJob{"a1", "https://x/a1", []byte("a")}
	b := FetchedJob{"b1", "https://x/b1", []byte("b")}

	r, err := s.ApplyPoll(t.Context(), cid, []FetchedJob{a, b}, t0, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Results) != 2 || r.Closed != 0 || !r.Results[0].Created || !r.Results[1].NewSnapshot {
		t.Fatalf("first poll: %+v", r)
	}
	if countKind(t, s, "normalize") != 2 || countKind(t, s, "detail") != 2 {
		t.Fatal("want 2 normalize and 2 detail items")
	}

	r, err = s.ApplyPoll(t.Context(), cid, []FetchedJob{a, b}, t0.Add(time.Hour), true, true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Results[0].NewSnapshot || r.Results[1].NewSnapshot || count(t, s, "work_items") != 4 {
		t.Fatalf("second poll: %+v", r)
	}

	r, err = s.ApplyPoll(t.Context(), cid, []FetchedJob{a}, t0.Add(2*time.Hour), false, true)
	if err != nil || r.Closed != 0 {
		t.Fatalf("closeMissing=false: %+v %v", r, err)
	}
	r, err = s.ApplyPoll(t.Context(), cid, []FetchedJob{a}, t0.Add(3*time.Hour), true, true)
	if err != nil || r.Closed != 1 {
		t.Fatalf("close: %+v %v", r, err)
	}
}

func TestApplyPollClosesOnlyThisCompany(t *testing.T) {
	s := openJobsStore(t)
	c1, c2 := addCompany(t, s, "a"), addCompany(t, s, "b")
	if _, err := s.UpsertJob(t.Context(), c2, FetchedJob{"x", "u", []byte("x")}, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyPoll(t.Context(), c1, []FetchedJob{{"a1", "u", []byte("a")}}, t0, true, false); err != nil {
		t.Fatal(err)
	}
	r, err := s.ApplyPoll(t.Context(), c1, nil, t0.Add(time.Hour), true, false)
	if err != nil || r.Closed != 1 {
		t.Fatalf("empty poll: %+v %v", r, err)
	}
	var open int
	if err := s.conn.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM jobs WHERE company_id = ? AND state = 'open'", c2).Scan(&open); err != nil || open != 1 {
		t.Fatalf("other company open jobs = %d, %v", open, err)
	}
}

func TestApplyPollDetailItemPayload(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	r, err := s.ApplyPoll(t.Context(), cid, []FetchedJob{{"a1", "u", []byte("a")}}, t0, false, true)
	if err != nil {
		t.Fatal(err)
	}
	var payload, key string
	if err := s.conn.QueryRowContext(t.Context(), "SELECT payload, dedupe_key FROM work_items WHERE kind = 'detail'").Scan(&payload, &key); err != nil {
		t.Fatal(err)
	}
	res := r.Results[0]
	job, snap := strconv.FormatInt(res.JobID, 10), strconv.FormatInt(res.SnapshotID, 10)
	if payload != `{"job_id":`+job+`,"snapshot_id":`+snap+`}` || key != "detail:"+snap {
		t.Fatalf("payload %s key %s", payload, key)
	}
}

func TestApplyPollQueuesNormalizeBeforeDetail(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	jobs := []FetchedJob{{"a1", "u", []byte("a")}, {"a2", "u", []byte("b")}}
	if _, err := s.ApplyPoll(t.Context(), cid, jobs, t0, true, true); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"normalize", "normalize", "detail", "detail"} {
		item, err := s.ClaimWorkItem(t.Context(), []string{"normalize", "detail"}, t0, time.Minute)
		if err != nil || item.Kind != want {
			t.Fatalf("claim %d = %q, %v, want %s", i, item.Kind, err, want)
		}
	}
}

func TestApplyPollRevertedPayload(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	for i, p := range []string{"A", "B", "A"} {
		r, err := s.ApplyPoll(t.Context(), cid, []FetchedJob{{"a1", "u", []byte(p)}}, t0.Add(time.Duration(i)*time.Hour), true, true)
		if err != nil || !r.Results[0].NewSnapshot {
			t.Fatalf("poll %d: %+v %v", i, r, err)
		}
	}
	if countKind(t, s, "normalize") != 3 || countKind(t, s, "detail") != 3 {
		t.Fatal("want 3 normalize and 3 detail items")
	}
}

func TestApplyPollAtomicRollback(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	// A nil payload breaks the snapshots NOT NULL constraint on the second job.
	_, err := s.ApplyPoll(t.Context(), cid, []FetchedJob{{"a1", "u", []byte("a")}, {"a2", "u", nil}}, t0, true, true)
	if err == nil {
		t.Fatal("want an error")
	}
	for _, table := range []string{"jobs", "snapshots", "work_items"} {
		if n := count(t, s, table); n != 0 {
			t.Fatalf("%s has %d rows after a failed poll", table, n)
		}
	}
}

// The detail item of a closed Job ends without a fetch, and an unchanged page
// gives no new Snapshot, so the reopen itself must queue the detail.
func TestApplyPollReopenQueuesDetail(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	jobs := []FetchedJob{{"a1", "u", []byte("a")}}
	poll := func(j []FetchedJob) {
		t.Helper()
		if _, err := s.ApplyPoll(t.Context(), cid, j, t0, true, true); err != nil {
			t.Fatal(err)
		}
	}
	poll(jobs)
	for range 2 {
		item, err := s.ClaimWorkItem(t.Context(), []string{"normalize", "detail"}, t0, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CompleteWorkItem(t.Context(), item.ID); err != nil {
			t.Fatal(err)
		}
	}
	poll(nil)
	poll(jobs)
	if n := countKind(t, s, "detail"); n != 2 {
		t.Fatalf("detail items = %d, want 2", n)
	}
}
