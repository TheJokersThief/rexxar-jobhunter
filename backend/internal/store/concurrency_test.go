package store

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// Each UpsertJob reads and then writes in one transaction. A transaction that
// takes the write lock only at its first write fails with SQLITE_BUSY when
// another writer committed after its read, and busy_timeout does not help.
func TestConcurrentWritersDoNotFail(t *testing.T) {
	s, err := Open(t.Context(), t.TempDir()+"/busy.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	company, err := s.CreateCompany(t.Context(), NewCompany{Name: "Acme", ATSKind: Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			for i := range 50 {
				job := FetchedJob{ExternalID: fmt.Sprintf("%d-%d", w, i), URL: "https://x", Payload: []byte(`{}`)}
				if _, err := s.UpsertJob(t.Context(), company.ID, job, time.Now()); err != nil {
					t.Errorf("writer %d: %v", w, err)
					return
				}
			}
		})
	}
	wg.Wait()
}
