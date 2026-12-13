package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func openJobsStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "jobs.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func addCompany(t *testing.T, s *Store, slug string) int64 {
	t.Helper()
	res, err := s.conn.ExecContext(t.Context(),
		`INSERT INTO companies (name, ats_kind, slug, created_at) VALUES (?, 'greenhouse', ?, ?)`,
		slug, slug, t0.Format(time.RFC3339))
	if err != nil {
		t.Fatalf("insert company: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

func count(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	if err := s.conn.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestUpsertJobCreatesSnapshotAndWorkItem(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	got, err := s.UpsertJob(t.Context(), cid, FetchedJob{"a1", "https://x/a1", []byte("v1")}, t0)
	if err != nil {
		t.Fatal(err)
	}
	want := UpsertResult{JobID: got.JobID, Created: true, NewSnapshot: true, SnapshotID: 1}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	var payload, key string
	if err := s.conn.QueryRow(`SELECT payload, dedupe_key FROM work_items WHERE kind='normalize'`).Scan(&payload, &key); err != nil {
		t.Fatal(err)
	}
	if payload != `{"snapshot_id":1}` || key != "normalize:1" {
		t.Errorf("work item = %q %q", payload, key)
	}

	t1 := t0.Add(time.Hour)
	got, err = s.UpsertJob(t.Context(), cid, FetchedJob{"a1", "https://x/a1", []byte("v1")}, t1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Created || got.NewSnapshot || got.Reopened || got.JobID != want.JobID {
		t.Errorf("repeat = %+v", got)
	}
	j, err := s.GetJob(t.Context(), got.JobID)
	if err != nil {
		t.Fatal(err)
	}
	if !j.LastSeen.Equal(t1) || !j.ContentChangedAt.Equal(t0) || !j.FirstSeen.Equal(t0) {
		t.Errorf("job times = %+v", j)
	}
	// A repeat adds neither a Snapshot nor a work item.
	if count(t, s, "snapshots") != 1 || count(t, s, "work_items") != 1 {
		t.Errorf("snapshots=%d work_items=%d", count(t, s, "snapshots"), count(t, s, "work_items"))
	}
}

func TestSnapshotOnlyOnChange(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	var id int64
	for i, p := range []string{"v1", "v1", "v2", "v1"} {
		r, err := s.UpsertJob(t.Context(), cid, FetchedJob{"a1", "u", []byte(p)}, t0.Add(time.Duration(i)*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		id = r.JobID
	}
	// A revert differs from the latest Snapshot, so it is stored again.
	if n := count(t, s, "snapshots"); n != 3 {
		t.Errorf("snapshots = %d, want 3", n)
	}
	if n := countKind(t, s, "normalize"); n != 3 {
		t.Errorf("normalize items = %d, want 3", n)
	}
	j, _ := s.GetJob(t.Context(), id)
	if !j.ContentChangedAt.Equal(t0.Add(3 * time.Hour)) {
		t.Errorf("content changed at = %v", j.ContentChangedAt)
	}
	snap, err := s.LatestSnapshot(t.Context(), id)
	if err != nil || string(snap.Payload) != "v1" {
		t.Errorf("latest = %+v, %v", snap, err)
	}
}

func TestSnapshotRevertMigration(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	if _, err := s.provider.DownTo(t.Context(), 3); err != nil {
		t.Fatal(err)
	}
	// The rows are inserted by hand: the current queries need the newest schema.
	hash := sha256.Sum256([]byte("A"))
	if _, err := s.conn.ExecContext(t.Context(),
		`INSERT INTO jobs (company_id, external_id, url, state, first_seen_at, last_seen_at, content_changed_at)
		 VALUES (?, 'a1', 'u', 'open', ?, ?, ?)`, cid, formatTime(t0), formatTime(t0), formatTime(t0)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.conn.ExecContext(t.Context(),
		`INSERT INTO snapshots (job_id, content_hash, payload, fetched_at)
		 SELECT id, ?, ?, ? FROM jobs WHERE external_id = 'a1'`,
		hex.EncodeToString(hash[:]), []byte("A"), formatTime(t0)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"B", "A"} {
		if _, err := s.UpsertJob(t.Context(), cid, FetchedJob{"a1", "u", []byte(p)}, t0); err != nil {
			t.Fatal(err)
		}
	}
	ids := func() string {
		var got string
		if err := s.conn.QueryRowContext(t.Context(),
			"SELECT group_concat(id) FROM (SELECT id FROM snapshots ORDER BY id)").Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := ids(); got != "1,2,3" {
		t.Fatalf("ids after up = %s, want 1,2,3", got)
	}
	if _, err := s.provider.DownTo(t.Context(), 3); err != nil {
		t.Fatal(err)
	}
	if got := ids(); got != "2,3" {
		t.Errorf("ids after down = %s, want 2,3", got)
	}
}

func TestCloseAndReopen(t *testing.T) {
	s := openJobsStore(t)
	a, b := addCompany(t, s, "a"), addCompany(t, s, "b")
	ra, _ := s.UpsertJob(t.Context(), a, FetchedJob{"a1", "u", []byte("x")}, t0)
	_, _ = s.UpsertJob(t.Context(), a, FetchedJob{"a2", "u", []byte("x")}, t0)
	rb, _ := s.UpsertJob(t.Context(), b, FetchedJob{"b1", "u", []byte("x")}, t0)

	t2 := t0.Add(time.Hour)
	n, err := s.CloseMissingJobs(t.Context(), a, []string{"a2"}, t2)
	if err != nil || n != 1 {
		t.Fatalf("close = %d, %v", n, err)
	}
	// Already-closed jobs are not re-closed or counted.
	n, _ = s.CloseMissingJobs(t.Context(), a, []string{"a2"}, t2.Add(time.Hour))
	if n != 0 {
		t.Errorf("re-close = %d", n)
	}
	j, _ := s.GetJob(t.Context(), ra.JobID)
	if j.State != "closed" || j.ClosedAt == nil || !j.ClosedAt.Equal(t2) {
		t.Errorf("closed job = %+v", j)
	}
	if jb, _ := s.GetJob(t.Context(), rb.JobID); jb.State != "open" {
		t.Errorf("other company job = %+v", jb)
	}

	r, err := s.UpsertJob(t.Context(), a, FetchedJob{"a1", "u", []byte("x")}, t2.Add(2*time.Hour))
	if err != nil || !r.Reopened || r.Created {
		t.Fatalf("reopen = %+v, %v", r, err)
	}
	j, _ = s.GetJob(t.Context(), ra.JobID)
	if j.State != "open" || j.ClosedAt != nil || !j.FirstSeen.Equal(t0) {
		t.Errorf("reopened job = %+v", j)
	}
}

func TestCloseWithEmptySeen(t *testing.T) {
	s := openJobsStore(t)
	a := addCompany(t, s, "a")
	_, _ = s.UpsertJob(t.Context(), a, FetchedJob{"a1", "u", []byte("x")}, t0)
	_, _ = s.UpsertJob(t.Context(), a, FetchedJob{"a2", "u", []byte("x")}, t0)
	n, err := s.CloseMissingJobs(t.Context(), a, []string{}, t0.Add(time.Hour))
	if err != nil || n != 2 {
		t.Errorf("close = %d, %v", n, err)
	}
}

func TestGetJobNotFound(t *testing.T) {
	s := openJobsStore(t)
	if _, err := s.GetJob(t.Context(), 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetJob = %v", err)
	}
	if _, err := s.LatestSnapshot(t.Context(), 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("LatestSnapshot = %v", err)
	}
}

func TestCareersJobIsFirstSeenAtFirstNormalize(t *testing.T) {
	s := openJobsStore(t)
	cid := addCompany(t, s, "a")
	if _, err := s.conn.ExecContext(t.Context(), `UPDATE companies SET ats_kind = 'careers' WHERE id = ?`, cid); err != nil {
		t.Fatal(err)
	}
	job := FetchedJob{"a1", "u", []byte("v1")}
	res, err := s.UpsertJob(t.Context(), cid, job, t0)
	if err != nil {
		t.Fatal(err)
	}
	save := func() {
		t.Helper()
		if err := s.SaveNormalized(t.Context(), res.JobID, 1, "k", NormalizedJob{Title: "T"}); err != nil {
			t.Fatal(err)
		}
	}
	// The user marks a list as seen after the Poll, before the detail arrives.
	mark := t0.Add(time.Hour)
	save()
	isNew, err := s.JobsSeenAfter(t.Context(), mark)
	if err != nil || !isNew[res.JobID] {
		t.Fatalf("new = %v, %v, want the Job", isNew, err)
	}

	// A fixed time shows a move that the one second resolution would hide.
	if _, err := s.conn.ExecContext(t.Context(),
		`UPDATE jobs SET first_seen_at = ?, state = 'closed' WHERE id = ?`, formatTime(mark), res.JobID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertJob(t.Context(), cid, job, mark.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	save()
	j, err := s.GetJob(t.Context(), res.JobID)
	if err != nil || j.State != "open" || !j.FirstSeen.Equal(mark) {
		t.Fatalf("after reopen: %s first seen %v, %v, want %v", j.State, j.FirstSeen, err, mark)
	}
}
