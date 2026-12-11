package queue_test

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

var schedT0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func schedSetup(t *testing.T, now *time.Time) (*store.Store, *queue.Scheduler) {
	t.Helper()
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	sc := queue.NewScheduler(s, queue.ScheduleConfig{
		DefaultInterval: time.Hour,
		Jitter:          10 * time.Second,
		Rand:            func() float64 { return 0.5 },
		Now:             func() time.Time { return *now },
	})
	return s, sc
}

func schedCompany(t *testing.T, s *store.Store, slug string) store.Company {
	t.Helper()
	c, err := s.CreateCompany(t.Context(), store.NewCompany{Name: slug, ATSKind: store.Greenhouse, Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func payload(id int64) string { return `{"company_id":` + strconv.FormatInt(id, 10) + `}` }

func TestSchedTickIdempotent(t *testing.T) {
	now := schedT0
	s, sc := schedSetup(t, &now)
	c := schedCompany(t, s, "a")

	for i, want := range []int{1, 0} {
		got, err := sc.Tick(t.Context())
		if err != nil || got != want {
			t.Fatalf("tick %d = %d, %v; want %d", i, got, err, want)
		}
	}
	if _, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now, time.Minute); err == nil {
		t.Fatal("item claimable before jitter elapsed")
	}
	item, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now.Add(5*time.Second), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if item.Payload != payload(c.ID) || item.Kind != "poll" {
		t.Fatalf("item = %+v", item)
	}
	if _, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now.Add(10*time.Second), time.Minute); err == nil {
		t.Fatal("second item queued")
	}
}

func TestSchedDisabledCompany(t *testing.T) {
	now := schedT0
	s, sc := schedSetup(t, &now)
	c := schedCompany(t, s, "a")
	if err := s.SetCompanyEnabled(t.Context(), c.ID, false); err != nil {
		t.Fatal(err)
	}
	if got, err := sc.Tick(t.Context()); err != nil || got != 0 {
		t.Fatalf("tick = %d, %v", got, err)
	}
}

func TestSchedTickAfterComplete(t *testing.T) {
	now := schedT0
	s, sc := schedSetup(t, &now)
	c := schedCompany(t, s, "a")
	if got, _ := sc.Tick(t.Context()); got != 1 {
		t.Fatalf("first tick = %d", got)
	}
	item, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now.Add(time.Minute), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteWorkItem(t.Context(), item.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPoll(t.Context(), c.ID, now, 0, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := sc.Tick(t.Context()); got != 0 {
		t.Fatalf("tick before interval = %d", got)
	}
	now = now.Add(time.Hour)
	if got, err := sc.Tick(t.Context()); err != nil || got != 1 {
		t.Fatalf("tick after interval = %d, %v", got, err)
	}
}

func TestSchedPerCompanyInterval(t *testing.T) {
	now := schedT0
	s, sc := schedSetup(t, &now)
	fast := schedCompany(t, s, "fast")
	slow := schedCompany(t, s, "slow")
	if err := s.SetCompanyPollInterval(t.Context(), fast.ID, time.Minute); err != nil {
		t.Fatal(err)
	}
	for _, c := range []store.Company{fast, slow} {
		if err := s.RecordPoll(t.Context(), c.ID, now, 0, ""); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(2 * time.Minute)
	if got, err := sc.Tick(t.Context()); err != nil || got != 1 {
		t.Fatalf("tick = %d, %v; want only the 60s Company", got, err)
	}
	item, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now.Add(time.Minute), time.Minute)
	if err != nil || item.Payload != payload(fast.ID) {
		t.Fatalf("item = %+v, %v", item, err)
	}
}

func TestSchedRevivesDeadPoll(t *testing.T) {
	now := schedT0
	s, sc := schedSetup(t, &now)
	schedCompany(t, s, "a")
	tick := func(want int) {
		t.Helper()
		if got, err := sc.Tick(t.Context()); err != nil || got != want {
			t.Fatalf("tick at %v = %d, %v; want %d", now, got, err, want)
		}
	}
	claim := func() store.WorkItem {
		t.Helper()
		item, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now.Add(time.Minute), 24*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	tick(1)
	var id int64
	for range 5 {
		item := claim()
		id = item.ID
		tick(0) // A leased item is left as it is.
		// The last failure is long after the item was first due.
		now = now.Add(10 * time.Minute)
		if _, err := s.FailWorkItem(t.Context(), item.ID, "boom", now); err != nil {
			t.Fatal(err)
		}
	}

	// No Poll was recorded, so the Company is due, but the failure is recent.
	now = now.Add(time.Hour - time.Second)
	tick(0)
	now = now.Add(time.Second)
	tick(1)
	if item := claim(); item.ID != id || item.Attempts != 1 {
		t.Fatalf("revived = %+v, want id %d with 1 attempt", item, id)
	}
}

func TestEnqueuePollRevivesDeadItem(t *testing.T) {
	now := schedT0
	s, _ := schedSetup(t, &now)
	c := schedCompany(t, s, "a")
	id, err := queue.EnqueuePoll(t.Context(), s, c.ID, now, now)
	if err != nil || id == 0 {
		t.Fatalf("EnqueuePoll = %d, %v", id, err)
	}
	for range 5 {
		if _, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now, time.Minute); err != nil {
			t.Fatal(err)
		}
		if _, err := s.FailWorkItem(t.Context(), id, "boom", now); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := queue.EnqueuePoll(t.Context(), s, c.ID, now, now); err != nil || got != id {
		t.Fatalf("EnqueuePoll = %d, %v; want %d", got, err, id)
	}
}

func TestPollNow(t *testing.T) {
	now := schedT0
	s, _ := schedSetup(t, &now)
	c := schedCompany(t, s, "a")
	pollNow := func(at time.Time, want bool) {
		t.Helper()
		got, err := queue.PollNow(t.Context(), s, c.ID, at, now)
		if err != nil || got != want {
			t.Fatalf("PollNow = %v, %v; want %v", got, err, want)
		}
	}
	claim := func() store.WorkItem {
		t.Helper()
		item, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return item
	}

	// A queued item that waits for later runs now, and stays the only one.
	id, err := queue.EnqueuePoll(t.Context(), s, c.ID, now.Add(time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	pollNow(now, true)
	pollNow(now, false)
	pollNow(now.Add(time.Minute), false) // It is never put back.
	item := claim()
	if item.ID != id || item.Payload != payload(c.ID) {
		t.Fatalf("item = %+v", item)
	}
	pollNow(now, false) // A leased item is left as it is.

	// A dead item is revived, also when its last retry time is still to come.
	for {
		dead, err := s.FailWorkItem(t.Context(), id, "boom", now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if dead {
			break
		}
		now = now.Add(time.Hour)
		claim()
	}
	pollNow(now, true)
	if item := claim(); item.ID != id || item.Attempts != 1 {
		t.Fatalf("revived = %+v", item)
	}
}
