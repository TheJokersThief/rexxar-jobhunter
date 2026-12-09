package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestJobDetailUpsert(t *testing.T) {
	s := openTestStore(t)
	cid := newPollCompany(t, s)
	r, err := s.UpsertJob(t.Context(), cid, store.FetchedJob{ExternalID: "a1", URL: "u", Payload: []byte("v1")}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveJobDetail(t.Context(), r.JobID, "2026-01-01T00:00:00Z", []byte("{}"), t0); err != nil {
		t.Fatal(err)
	}
	t1 := t0.Add(time.Hour)
	if err := s.SaveJobDetail(t.Context(), r.JobID, "2026-01-02T00:00:00Z", []byte(`{"a":1}`), t1); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetJobDetail(t.Context(), r.JobID)
	if err != nil {
		t.Fatal(err)
	}
	if got.JobID != r.JobID || got.SourceUpdatedAt != "2026-01-02T00:00:00Z" || string(got.Payload) != `{"a":1}` || !got.FetchedAt.Equal(t1) {
		t.Errorf("got %+v", got)
	}
}

func TestJobDetailNotFound(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.GetJobDetail(t.Context(), 99); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
