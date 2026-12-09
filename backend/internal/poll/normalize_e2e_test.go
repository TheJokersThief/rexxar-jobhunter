package poll_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestE2ENormalize(t *testing.T) {
	e := newE2E(t)
	ctx := t.Context()
	n := &normalize.Normalizer{Store: e.s}
	e.runner.Handle("normalize", n.Handle, func(store.WorkItem) string { return "" })

	check := func() {
		t.Helper()
		for id := int64(1); id <= 3; id++ {
			job, err := e.s.GetNormalized(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if job.Title != fmt.Sprintf("Engineer %d", id) || job.Description != fmt.Sprintf("Build %d", id) {
				t.Errorf("job %d = %+v", id, job)
			}
			if job.SalaryMin == nil || job.SalaryMax == nil || *job.SalaryMin != 1000 || *job.SalaryMax != 2000 {
				t.Errorf("job %d salary = %v %v", id, job.SalaryMin, job.SalaryMax)
			}
		}
	}
	e.tickAndDrain(t)
	check()

	// The second Poll serves the same payloads.
	e.now = e.now.Add(2 * time.Hour)
	e.tickAndDrain(t)
	check()
}
