package jobapi_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/poll"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// workdayBoard lists the postings in ids and serves the detail of each.
type workdayBoard struct {
	mu      sync.Mutex
	ids     []int
	details int
}

func (b *workdayBoard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.Method == http.MethodGet {
		b.details++
		_, _ = fmt.Fprint(w, `{"jobPostingInfo":{"jobDescription":"<p>Run it.</p>","location":"Cork, Ireland"}}`)
		return
	}
	var items []string
	for _, id := range b.ids {
		items = append(items, fmt.Sprintf(`{"title":"Job %d","externalPath":"/job/x/Job_%d","postedOn":"Posted %d Days Ago"}`,
			id, id, b.details))
	}
	_, _ = fmt.Fprintf(w, `{"total":%d,"jobPostings":[%s]}`, len(items), strings.Join(items, ","))
}

func TestWorkdayBoard(t *testing.T) {
	ctx := t.Context()
	board := &workdayBoard{ids: []int{1, 2}}
	server := httptest.NewServer(board)
	t.Cleanup(server.Close)
	db := openStore(t)
	company, err := db.CreateCompany(ctx, store.NewCompany{Name: "Acme", ATSKind: store.Workday, Slug: "acme/wd1/x"})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	clock := func() time.Time { return now }
	poller := poll.NewPoller(db, &ats.Client{WorkdayURL: server.URL})
	poller.Now = clock
	runner := queue.New(db, queue.Config{Now: clock})
	runner.Handle("poll", poller.HandlePoll, poller.HostOf)
	runner.Handle("detail", poller.HandleDetail, poller.HostOf)
	runner.Handle("normalize", (&normalize.Normalizer{Store: db}).Handle, nil)
	repoll := func(ids ...int) {
		t.Helper()
		board.mu.Lock()
		board.ids = ids
		board.mu.Unlock()
		now = now.Add(2 * time.Hour)
		if _, err := queue.EnqueuePoll(ctx, db, company.ID, now, now); err != nil {
			t.Fatal(err)
		}
		for range 50 {
			ran, err := runner.RunOnce(ctx)
			if err != nil {
				t.Fatalf("RunOnce: %v", err)
			}
			if !ran {
				return
			}
		}
		t.Fatal("runner did not go idle")
	}

	repoll(1, 2)
	jobs := list(t, newClient(t, db), 0, "").GetJobs()
	if got := slices.Sorted(slices.Values(titles(jobs))); !slices.Equal(got, []string{"Job 1", "Job 2"}) {
		t.Fatalf("titles = %q", got)
	}
	if got := jobs[0].GetLocations(); !slices.Equal(got, []string{"Cork, Ireland"}) || board.details != 2 {
		t.Errorf("locations = %q, details = %d", got, board.details)
	}

	// A new Job is the only one that needs a detail, and a gone one closes.
	repoll(1, 3)
	if board.details != 3 {
		t.Errorf("details = %d, want 3", board.details)
	}
	got := list(t, newClient(t, db), 0, "").GetJobs()
	if open := slices.Sorted(slices.Values(titles(got))); !slices.Equal(open, []string{"Job 1", "Job 3"}) {
		t.Errorf("titles = %q", open)
	}
}
