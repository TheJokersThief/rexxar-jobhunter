package poll_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/poll"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

type env struct {
	t       *testing.T
	s       *store.Store
	p       *poll.Poller
	company store.Company
	handler atomic.Value // http.HandlerFunc
	hits    atomic.Int32
	now     time.Time
}

func newEnv(t *testing.T, kind store.ATSKind) *env {
	t.Helper()
	s, err := store.Open(t.Context(), t.TempDir()+"/t.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	e := &env{t: t, s: s, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.hits.Add(1)
		e.handler.Load().(http.HandlerFunc)(w, r)
	}))
	t.Cleanup(srv.Close)
	e.p = poll.NewPoller(s, &ats.Client{BaseURL: srv.URL})
	e.p.Now = func() time.Time { return e.now }
	e.company, err = s.CreateCompany(t.Context(), store.NewCompany{Name: "Acme", ATSKind: kind, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) serveJobs(n int) {
	e.handler.Store(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		var parts []string
		for i := 1; i <= n; i++ {
			parts = append(parts, fmt.Sprintf(`{"id":%d,"absolute_url":"https://x/%d","updated_at":"2026-01-01T00:00:00Z"}`, i, i))
		}
		_, _ = fmt.Fprintf(w, `{"jobs":[%s],"meta":{"total":%d}}`, strings.Join(parts, ","), n)
	}))
}

func (e *env) serveStatus(code int, hdr ...string) {
	e.handler.Store(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(hdr); i += 2 {
			w.Header().Set(hdr[i], hdr[i+1])
		}
		w.WriteHeader(code)
	}))
}

func (e *env) item() store.WorkItem {
	return store.WorkItem{Kind: "poll", Payload: fmt.Sprintf(`{"company_id":%d}`, e.company.ID)}
}

func (e *env) info() store.PollInfo {
	e.t.Helper()
	i, err := e.s.PollInfo(e.t.Context(), e.company.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return i
}

func (e *env) handle() error {
	e.now = e.now.Add(time.Minute)
	return e.p.HandlePoll(e.t.Context(), e.item())
}

func (e *env) mustHandle() {
	e.t.Helper()
	if err := e.handle(); err != nil {
		e.t.Fatal(err)
	}
}

// pending claims every queued normalize and detail item and returns how many.
func (e *env) pending() int {
	e.t.Helper()
	n := 0
	far := e.now.Add(1000 * time.Hour)
	for _, kind := range []string{"normalize", "detail"} {
		for range 100 {
			if _, err := e.s.ClaimWorkItem(e.t.Context(), []string{kind}, far, 100000*time.Hour); err != nil {
				break
			}
			n++
		}
	}
	return n
}

func TestSuccessfulPoll(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	e.serveJobs(2)
	e.mustHandle()
	if i := e.info(); i.OpenJobs != 2 || i.ConsecutiveFailures != 0 || i.LastError != "" {
		t.Fatalf("info = %+v", i)
	}
	if n := e.pending(); n != 4 {
		t.Fatalf("work items = %d, want 4", n)
	}
}

func TestFailedPollClosesNothing(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	e.serveJobs(3)
	e.mustHandle()
	e.serveStatus(500)
	if err := e.handle(); err == nil {
		t.Fatal("want error")
	}
	if i := e.info(); i.OpenJobs != 3 || i.ConsecutiveFailures != 1 {
		t.Fatalf("info = %+v", i)
	}
}

func TestTruncatedPollClosesNothing(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	e.serveJobs(3)
	e.mustHandle()
	e.handler.Store(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jobs":[{"id":1,"absolute_url":"u","updated_at":"x"}],"meta":{"total":3}}`))
	}))
	err := e.handle()
	if !errors.Is(err, ats.ErrIncomplete) {
		t.Fatalf("err = %v", err)
	}
	if i := e.info(); i.OpenJobs != 3 {
		t.Fatalf("open = %d", i.OpenJobs)
	}
}

func TestRateLimited(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	e.serveStatus(429, "Retry-After", "30")
	err := e.handle()
	var ra *queue.RetryAfterError
	if !errors.As(err, &ra) || ra.After != 30*time.Second {
		t.Fatalf("err = %v", err)
	}
	if e.info().ConsecutiveFailures != 1 {
		t.Fatal("failure not recorded")
	}
}

func TestEmptyGuard(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	e.serveJobs(5)
	e.mustHandle()
	e.serveJobs(0)
	e.mustHandle()
	i := e.info()
	if i.OpenJobs != 5 || i.LastError != "empty result from a board with open jobs" {
		t.Fatalf("info = %+v", i)
	}
	e.mustHandle()
	if i := e.info(); i.OpenJobs != 0 || i.LastError != "" {
		t.Fatalf("info = %+v", i)
	}
}

func TestEmptySmallBoard(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	e.serveJobs(2)
	e.mustHandle()
	e.serveJobs(0)
	e.mustHandle()
	if i := e.info(); i.OpenJobs != 0 {
		t.Fatalf("open = %d", i.OpenJobs)
	}
}

func TestGoneJobCloses(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	e.serveJobs(3)
	e.mustHandle()
	e.serveJobs(2)
	e.mustHandle()
	if i := e.info(); i.OpenJobs != 2 {
		t.Fatalf("open = %d", i.OpenJobs)
	}
}

func TestReopen(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	e.serveJobs(3)
	e.mustHandle()
	e.serveJobs(2)
	e.mustHandle()
	e.serveJobs(3)
	e.mustHandle()
	if i := e.info(); i.OpenJobs != 3 {
		t.Fatalf("open = %d", i.OpenJobs)
	}
}

func TestUnchangedPollQueuesNothing(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	e.serveJobs(2)
	e.mustHandle()
	e.pending()
	e.mustHandle()
	if n := e.pending(); n != 0 {
		t.Fatalf("work items = %d, want 0", n)
	}
}

func TestUnknownCompanyNotFound(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	err := e.p.HandlePoll(t.Context(), store.WorkItem{Payload: `{"company_id":999}`})
	if err != nil || e.hits.Load() != 0 {
		t.Fatalf("err = %v hits = %d", err, e.hits.Load())
	}
}

func TestDisabledCompanySkipped(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	if err := e.s.SetCompanyEnabled(t.Context(), e.company.ID, false); err != nil {
		t.Fatal(err)
	}
	e.serveJobs(1)
	e.mustHandle()
	if e.hits.Load() != 0 {
		t.Fatal("fetched a disabled company")
	}
}

func TestHostOf(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	if h := e.p.HostOf(e.item()); h != "boards-api.greenhouse.io" {
		t.Fatalf("host = %q", h)
	}
}

// A Job that was marked as seen while the request ran must still count as new.
func TestFirstSeenIsAfterTheRequest(t *testing.T) {
	e := newEnv(t, store.Greenhouse)
	before := e.now
	e.handler.Store(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		e.now = before.Add(time.Minute)
		_, _ = w.Write([]byte(`{"jobs":[{"id":1}],"meta":{"total":1}}`))
	}))
	e.mustHandle()
	job, err := e.s.GetJob(t.Context(), 1)
	if err != nil || !job.FirstSeen.Equal(before.Add(time.Minute)) {
		t.Fatalf("first seen = %v, %v", job.FirstSeen, err)
	}
}

func TestPollRevivesCareersDetails(t *testing.T) {
	e := newEnv(t, store.Careers)
	const sitemap = `<urlset><url><loc>https://careers.example.com/job/1/One</loc></url>` +
		`<url><loc>https://careers.example.com/job/2/Two</loc></url>` +
		`<url><loc>https://careers.example.com/job/3/Three</loc></url></urlset>`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sitemap.xml" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(sitemap))
	}))
	t.Cleanup(srv.Close)
	transport := srv.Client().Transport.(*http.Transport).Clone()
	transport.TLSClientConfig.InsecureSkipVerify = true
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	e.p.ATS.CareerSiteTransport = transport
	var err error
	e.company, err = e.s.CreateCompany(t.Context(), store.NewCompany{
		Name: "Careers", ATSKind: store.Careers, Slug: "careers.example.com/sitemap.xml",
	})
	if err != nil {
		t.Fatal(err)
	}
	e.mustHandle()

	// One item died of a refusal, one of an outage, and one of a page without
	// job data.
	causes := []string{ats.ErrBlocked.Error(), "dial tcp: timeout", ats.ErrIncomplete.Error() + ": no job posting"}
	claim := func() (store.WorkItem, error) {
		return e.s.ClaimWorkItem(t.Context(), []string{"detail"}, e.now, time.Hour)
	}
	for _, cause := range causes {
		item, err := claim()
		if err != nil {
			t.Fatal(err)
		}
		for dead := false; !dead; {
			if dead, err = e.s.FailWorkItem(t.Context(), item.ID, cause, e.now); err != nil {
				t.Fatal(err)
			}
			if !dead {
				if item, err = claim(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	e.mustHandle()
	var got []int64
	for {
		item, err := claim()
		if err != nil {
			break
		}
		got = append(got, item.Attempts)
		if err := e.s.CompleteWorkItem(t.Context(), item.ID); err != nil {
			t.Fatal(err)
		}
	}
	// The refused one starts again, the outage gets one try.
	if !slices.Equal(got, []int64{1, 5}) {
		t.Errorf("attempts = %v", got)
	}
}
