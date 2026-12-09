package store_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestPollInfoCountsOnlyOpen(t *testing.T) {
	s := openTestStore(t)
	cid := newPollCompany(t, s)
	for i := range 3 {
		if _, err := s.UpsertJob(t.Context(), cid, store.FetchedJob{ExternalID: fmt.Sprint(i), URL: "u", Payload: []byte("p")}, t0); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.PollInfo(t.Context(), cid)
	if err != nil {
		t.Fatal(err)
	}
	if want := (store.PollInfo{OpenJobs: 3}); got != want {
		t.Errorf("got %+v want %+v", got, want)
	}

	if _, err := s.CloseMissingJobs(t.Context(), cid, []string{"0"}, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPoll(t.Context(), cid, t0, 0, "boom"); err != nil {
		t.Fatal(err)
	}
	got, err = s.PollInfo(t.Context(), cid)
	if err != nil {
		t.Fatal(err)
	}
	if want := (store.PollInfo{OpenJobs: 1, ConsecutiveFailures: 1, LastError: "boom"}); got != want {
		t.Errorf("got %+v want %+v", got, want)
	}
}

func TestPollInfoUnknownCompany(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.PollInfo(t.Context(), 99); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
