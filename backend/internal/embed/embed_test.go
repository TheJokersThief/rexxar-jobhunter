package embed_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/embed"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// fake records the texts that it is asked to embed.
type fake struct {
	mu    sync.Mutex
	texts []string
}

func (f *fake) Embed(_ context.Context, text string) ([]float32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.texts = append(f.texts, text)
	return []float32{1, 0}, nil
}

func (f *fake) Close() error { return nil }

func (f *fake) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.texts...)
}

type fixture struct {
	db      *store.Store
	company int64
}

func open(t *testing.T) fixture {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	c, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{db: db, company: c.ID}
}

func (f fixture) job(t *testing.T, external, title, description string) int64 {
	t.Helper()
	res, err := f.db.UpsertJob(t.Context(), f.company, store.FetchedJob{ExternalID: external, Payload: []byte(`{}`)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.save(t, res.JobID, title, description)
	return res.JobID
}

func (f fixture) save(t *testing.T, id int64, title, description string) {
	t.Helper()
	err := f.db.SaveNormalized(t.Context(), id, 1, "in",
		store.NormalizedJob{Title: title, Description: description, EmploymentType: "unknown"})
	if err != nil {
		t.Fatal(err)
	}
}

// run starts a Service and returns how to stop it.
func run(t *testing.T, s *embed.Service) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx)
	}()
	stop := func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)
	return stop
}

func service(db *store.Store, model string, embedder embed.Embedder) *embed.Service {
	return &embed.Service{
		Store: db, Model: model, Interval: 10 * time.Millisecond,
		Load: func(context.Context) (embed.Embedder, error) { return embedder, nil },
	}
}

func wait(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no %s", what)
		}
	}
}

func TestBackfillThenOnlyChanges(t *testing.T) {
	f := open(t)
	first := f.job(t, "1", "Engineer", "We are Acme.\nBuild servers.")
	f.job(t, "2", "Designer", "We are Acme.\nDraw screens.")
	f.job(t, "3", "Seller", "We are Acme.\nSell things.")
	embedder := &fake{}
	stop := run(t, service(f.db, "m1", embedder))

	wait(t, "backfill", func() bool { return len(embedder.seen()) == 3 })
	// The text that every posting of the Company has is left out.
	if got := embedder.seen()[0]; got != "Engineer\n\nBuild servers." {
		t.Errorf("text = %q", got)
	}

	// The same content again embeds nothing, and a change embeds only that Job.
	f.save(t, first, "Engineer", "We are Acme.\nBuild servers.")
	f.save(t, first, "Engineer", "We are Acme.\nBuild databases.")
	wait(t, "second embedding", func() bool { return len(embedder.seen()) == 4 })
	time.Sleep(100 * time.Millisecond)
	if got := embedder.seen(); len(got) != 4 || !strings.Contains(got[3], "databases") {
		t.Errorf("texts = %q", got)
	}
	stop()

	// A restart embeds nothing again, and another model embeds all.
	again := &fake{}
	stop = run(t, service(f.db, "m1", again))
	time.Sleep(200 * time.Millisecond)
	stop()
	if got := again.seen(); len(got) != 0 {
		t.Errorf("a restart embedded %q", got)
	}
	other := &fake{}
	run(t, service(f.db, "m2", other))
	wait(t, "embedding with the new model", func() bool { return len(other.seen()) == 3 })
}

func TestLoadIsTriedAgain(t *testing.T) {
	f := open(t)
	f.job(t, "1", "Engineer", "Build servers.")
	embedder := &fake{}
	tries := 0
	s := service(f.db, "m", embedder)
	s.Retry = time.Millisecond
	s.Load = func(context.Context) (embed.Embedder, error) {
		tries++
		switch tries {
		case 1:
			return nil, errors.New("no network")
		case 2:
			panic("bad model")
		}
		return embedder, nil
	}
	run(t, s)
	wait(t, "embedding after the failures", func() bool { return len(embedder.seen()) == 1 })
}

// Until the model is ready, nothing is queued.
func TestNothingIsQueuedWithoutAModel(t *testing.T) {
	f := open(t)
	f.job(t, "1", "Engineer", "Build servers.")
	s := service(f.db, "m", nil)
	s.Load = func(context.Context) (embed.Embedder, error) { return nil, errors.New("no network") }
	stop := run(t, s)
	time.Sleep(50 * time.Millisecond)
	stop()
	if _, err := f.db.ClaimWorkItem(t.Context(), []string{store.EmbedKind}, time.Now().Add(time.Hour), time.Minute); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("claim = %v, want nothing queued", err)
	}
}
