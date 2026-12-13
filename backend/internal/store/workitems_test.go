package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestEnqueueDedupe(t *testing.T) {
	s := openTestStore(t)
	id, err := s.Enqueue(t.Context(), "poll", `{}`, "poll:1", t0, t0)
	if err != nil || id == 0 {
		t.Fatalf("Enqueue = %d, %v", id, err)
	}
	id, err = s.Enqueue(t.Context(), "poll", `{}`, "poll:1", t0, t0)
	if err != nil || id != 0 {
		t.Errorf("duplicate Enqueue = %d, %v, want 0, nil", id, err)
	}
}

func TestClaimSkipsFuture(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.Enqueue(t.Context(), "poll", `{}`, "k", t0.Add(time.Hour), t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, t0, time.Minute); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("claim err = %v, want ErrNotFound", err)
	}
	if _, err := s.ClaimWorkItem(t.Context(), nil, t0, time.Minute); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("empty kinds err = %v, want ErrNotFound", err)
	}
	got, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, t0.Add(time.Hour), time.Minute)
	if err != nil || got.Attempts != 1 || got.MaxAttempts != 5 {
		t.Errorf("claim = %+v, %v", got, err)
	}
}

func TestClaimReclaimsExpiredLease(t *testing.T) {
	s := openTestStore(t)
	id, _ := s.Enqueue(t.Context(), "poll", `{}`, "k", t0, t0)
	if _, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, t0, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, t0.Add(30*time.Second), time.Minute); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("live lease claimed: %v", err)
	}
	got, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, t0.Add(2*time.Minute), time.Minute)
	if err != nil || got.ID != id || got.Attempts != 2 {
		t.Errorf("reclaim = %+v, %v", got, err)
	}
}

func TestCompleteFreesDedupeKey(t *testing.T) {
	s := openTestStore(t)
	id, _ := s.Enqueue(t.Context(), "poll", `{}`, "k", t0, t0)
	if err := s.CompleteWorkItem(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	id2, err := s.Enqueue(t.Context(), "poll", `{}`, "k", t0, t0)
	if err != nil || id2 == 0 || id2 == id {
		t.Errorf("re-Enqueue = %d, %v", id2, err)
	}
	if err := s.CompleteWorkItem(t.Context(), 999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("complete unknown = %v", err)
	}
}

func TestTwoClaimsDistinct(t *testing.T) {
	s := openTestStore(t)
	_, _ = s.Enqueue(t.Context(), "poll", `{}`, "a", t0, t0)
	_, _ = s.Enqueue(t.Context(), "poll", `{}`, "b", t0, t0)
	a, err1 := s.ClaimWorkItem(t.Context(), []string{"poll"}, t0, time.Minute)
	b, err2 := s.ClaimWorkItem(t.Context(), []string{"poll"}, t0, time.Minute)
	if err1 != nil || err2 != nil || a.ID == b.ID {
		t.Errorf("claims = %+v %+v, %v %v", a, b, err1, err2)
	}
}

// A detail item goes after all other work, also when it is older.
func TestClaimTwoKinds(t *testing.T) {
	s := openTestStore(t)
	detail, _ := s.Enqueue(t.Context(), "detail", `{}`, "d1", t0, t0)
	poll, _ := s.Enqueue(t.Context(), "poll", `{}`, "p1", t0.Add(time.Second), t0)
	kinds := []string{"poll", "detail"}
	now := t0.Add(time.Minute)
	for _, want := range []int64{poll, detail} {
		got, err := s.ClaimWorkItem(t.Context(), kinds, now, time.Hour)
		if err != nil || got.ID != want {
			t.Fatalf("claim = %d, %v, want %d", got.ID, err, want)
		}
	}
	if _, err := s.ClaimWorkItem(t.Context(), kinds, now, time.Hour); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("third claim err = %v, want ErrNotFound", err)
	}
}

func TestClaimTwoKindsSkipsFutureAndHonoursLease(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.Enqueue(t.Context(), "poll", `{}`, "p1", t0.Add(time.Hour), t0); err != nil {
		t.Fatal(err)
	}
	kinds := []string{"poll", "detail"}
	if _, err := s.ClaimWorkItem(t.Context(), kinds, t0, time.Hour); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("future item claimed: %v", err)
	}
	now := t0.Add(2 * time.Hour)
	if _, err := s.ClaimWorkItem(t.Context(), kinds, now, time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimWorkItem(t.Context(), kinds, now.Add(time.Minute), time.Hour); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("leased item reclaimed early: %v", err)
	}
}

func TestClaimThreeKindsSkipsOtherKind(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.Enqueue(t.Context(), "normalize", `{}`, "n1", t0, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimWorkItem(t.Context(), []string{"poll", "detail", "other"}, t0, time.Hour); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("claim err = %v, want ErrNotFound", err)
	}
}

func TestFailNotLeased(t *testing.T) {
	s := openTestStore(t)
	id, _ := s.Enqueue(t.Context(), "poll", `{}`, "k", t0, t0)
	if _, err := s.FailWorkItem(t.Context(), id, "boom", t0); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("fail queued = %v, want ErrNotFound", err)
	}
}

func TestFailRetryThenDeadThenRetry(t *testing.T) {
	s := openTestStore(t)
	id, _ := s.Enqueue(t.Context(), "poll", `{}`, "k", t0, t0)
	now := t0
	for attempt := 1; attempt <= 5; attempt++ {
		got, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now, time.Minute)
		if err != nil || got.Attempts != int64(attempt) {
			t.Fatalf("claim %d = %+v, %v", attempt, got, err)
		}
		now = now.Add(time.Hour)
		dead, err := s.FailWorkItem(t.Context(), id, "boom", now)
		if err != nil || dead != (attempt == 5) {
			t.Fatalf("fail %d dead=%v err=%v", attempt, dead, err)
		}
	}
	dead, err := s.ListDeadWorkItems(t.Context())
	if err != nil || len(dead) != 1 || dead[0].ID != id || dead[0].LastError != "boom" {
		t.Fatalf("dead = %+v, %v", dead, err)
	}
	if id2, _ := s.Enqueue(t.Context(), "poll", `{}`, "k", t0, t0); id2 != 0 {
		t.Error("dead item must keep its dedupe key")
	}
	if err := s.RetryWorkItem(t.Context(), id, now); err != nil {
		t.Fatal(err)
	}
	if err := s.RetryWorkItem(t.Context(), id, now); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("retry non-dead = %v", err)
	}
	got, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, now, time.Minute)
	if err != nil || got.ID != id || got.Attempts != 1 {
		t.Errorf("claim after retry = %+v, %v", got, err)
	}
}

func TestListCompaniesDue(t *testing.T) {
	s := openTestStore(t)
	c, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "Stripe", ATSKind: store.Greenhouse, Slug: "stripe"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ListCompaniesDue(t.Context(), t0, time.Hour)
	if err != nil || len(got) != 1 || got[0].ID != c.ID {
		t.Errorf("due = %+v, %v", got, err)
	}
}
