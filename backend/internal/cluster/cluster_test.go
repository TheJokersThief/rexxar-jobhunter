package cluster_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/cluster"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/jobapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const model = "fake"

type fixture struct {
	t       *testing.T
	db      *store.Store
	path    string
	company int64
	next    int
	now     time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	company, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, db: db, path: path, company: company.ID, now: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}
}

func (f *fixture) service() *cluster.Service {
	return &cluster.Service{
		Store:         f.db,
		Model:         model,
		Result:        jobapi.DefaultResult(f.db, model),
		MinSimilarity: 0.9,
		MinSize:       2,
		Now:           func() time.Time { return f.now },
	}
}

// job adds a Job without a vector.
func (f *fixture) job(title, description string) int64 {
	f.t.Helper()
	f.next++
	res, err := f.db.UpsertJob(f.t.Context(), f.company,
		store.FetchedJob{ExternalID: strconv.Itoa(f.next), Payload: []byte(`{}`)}, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	n := store.NormalizedJob{Title: title, Description: description, EmploymentType: "unknown"}
	if err := f.db.SaveNormalized(f.t.Context(), res.JobID, 1, "in", n); err != nil {
		f.t.Fatal(err)
	}
	return res.JobID
}

func (f *fixture) embedded(title, description string, v ...float32) int64 {
	f.t.Helper()
	id := f.job(title, description)
	in, err := f.db.EmbedInput(f.t.Context(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.db.SaveEmbedding(f.t.Context(), id, model, "h", in, v); err != nil {
		f.t.Fatal(err)
	}
	return id
}

// two adds two groups of three Jobs and one Job that is like no other.
func (f *fixture) two() (backend, design []int64, loner int64) {
	f.t.Helper()
	backend = []int64{
		f.embedded("Golang Engineer", "You build services with Postgres.", 1, 0, 0),
		f.embedded("Golang Developer", "Our services use Postgres.", 0.99, 0.141, 0),
		f.embedded("Senior Golang Engineer", "Postgres and queues.", 0.98, 0, 0.199),
	}
	design = []int64{
		f.embedded("Product Designer", "You draw screens in Figma.", 0, 1, 0),
		f.embedded("Brand Designer", "Figma and illustration.", 0.141, 0.99, 0),
		f.embedded("Designer", "Prototypes in Figma.", 0, 0.98, 0.199),
	}
	loner = f.embedded("Accountant", "You close the books.", 0, 0, 1)
	return backend, design, loner
}

func refresh(t *testing.T, s *cluster.Service) cluster.Snapshot {
	t.Helper()
	if err := s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	snapshot, ok := current(t, s)
	if !ok {
		t.Fatal("no clusters were computed")
	}
	return snapshot
}

func current(t *testing.T, s *cluster.Service) (cluster.Snapshot, bool) {
	t.Helper()
	snapshot, ok, err := s.Current(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return snapshot, ok
}

// members returns the Jobs of each cluster, by id.
func members(s cluster.Snapshot) [][]int64 {
	out := [][]int64{}
	for _, c := range s.Clusters {
		out = append(out, slices.Sorted(slices.Values(c.Jobs)))
	}
	return out
}

func (f *fixture) ruleSet(name string, titles ...string) int64 {
	f.t.Helper()
	set, err := f.db.CreateRuleSet(f.t.Context(), titleSet(name, titles...))
	if err != nil {
		f.t.Fatal(err)
	}
	return set.ID
}

func titleSet(name string, titles ...string) *rulesv1.RuleSet {
	return &rulesv1.RuleSet{Name: name, SchemaVersion: 1, Rules: []*rulesv1.Rule{{
		Kind:      rulesv1.RuleKind_RULE_KIND_REQUIRE,
		Criterion: &rulesv1.Rule_Title{Title: &rulesv1.TitleCriterion{Values: titles}},
	}}}
}

func TestClustersAndLabels(t *testing.T) {
	f := newFixture(t)
	backend, design, _ := f.two()
	s := f.service()

	if _, ok := current(t, s); ok {
		t.Error("clusters before the first computation")
	}
	got := refresh(t, s)

	if want := [][]int64{backend, design}; !reflect.DeepEqual(members(got), want) {
		t.Fatalf("clusters = %v, want %v", members(got), want)
	}
	for i, want := range []string{"golang", "figma"} {
		terms := got.Clusters[i].Terms
		if !slices.Contains(terms, want) || len(terms) > 4 || slices.Contains(terms, "you") {
			t.Errorf("terms of cluster %d = %q, want %q and at most 4", i, terms, want)
		}
	}
	if got.Total != 7 || got.Compared != 7 || got.Outdated || got.Broken || !got.Computed.Equal(f.now) {
		t.Errorf("snapshot = %+v", got)
	}
}

func TestLabelsLeaveOutWhatACompanyRepeats(t *testing.T) {
	f := newFixture(t)
	about := "\nWe are cheerful pioneers."
	// No line of work is in more than half of the Jobs, so each one stays.
	f.embedded("Golang Engineer", "You build services with Postgres."+about, 1, 0, 0)
	f.embedded("Golang Engineer", "Our services use Postgres."+about, 0.99, 0.141, 0)
	f.embedded("Golang Engineer", "Postgres and queues."+about, 0.98, 0, 0.199)
	f.embedded("Accountant", "You close the books."+about, 0, 0, 1)
	f.embedded("Lawyer", "You read contracts.", 0, 1, 0)

	got := refresh(t, f.service())

	if len(got.Clusters) != 1 {
		t.Fatalf("clusters = %v", members(got))
	}
	terms := got.Clusters[0].Terms
	if !slices.Contains(terms, "golang") || !slices.Contains(terms, "postgres") ||
		slices.Contains(terms, "cheerful") || slices.Contains(terms, "pioneers") {
		t.Errorf("terms = %q", terms)
	}
}

// Average link joins by the mean of all pairs. Single link would chain all
// three Jobs of the first case into one cluster, and complete link would keep
// the third Job of the second case out.
func TestAverageLink(t *testing.T) {
	tests := []struct {
		name    string
		third   []float32
		similar float64
		want    int
	}{
		// At 0, 10 and 21 degrees. The third is 16 degrees from the first two.
		{name: "no chain", third: []float32{0.9336, 0.3584}, similar: 0.9659, want: 2},
		// At 0, 10 and 21 degrees, with a cut of 17 degrees.
		{name: "the mean counts", third: []float32{0.9336, 0.3584}, similar: 0.9563, want: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.embedded("a", "", 1, 0)
			f.embedded("b", "", 0.9848, 0.1736)
			f.embedded("c", "", tt.third...)
			s := f.service()
			s.MinSimilarity = tt.similar

			got := refresh(t, s)

			if len(got.Clusters) != 1 || len(got.Clusters[0].Jobs) != tt.want {
				t.Errorf("clusters = %v, want one of %d", members(got), tt.want)
			}
		})
	}
}

func TestNothingToCluster(t *testing.T) {
	f := newFixture(t)
	s := f.service()
	if got := refresh(t, s); len(got.Clusters) != 0 || got.Total != 0 {
		t.Errorf("empty = %+v", got)
	}

	// The first Jobs do not wait a day: nothing was compared yet.
	one := f.job("Engineer", "")
	if err := s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, ok := current(t, s); ok {
		t.Errorf("with an embedding to come = %+v, want nothing computed", got)
	}
	in, err := f.db.EmbedInput(t.Context(), one)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.SaveEmbedding(t.Context(), one, model, "h", in, []float32{1}); err != nil {
		t.Fatal(err)
	}
	if got := refresh(t, s); len(got.Clusters) != 0 || got.Total != 1 || got.Compared != 1 {
		t.Errorf("one Job = %+v", got)
	}
}

func TestWaitsForTheEmbeddingsThenLeavesOutWhatFailed(t *testing.T) {
	f := newFixture(t)
	backend, design, _ := f.two()
	failing := f.job("Golang Engineer", "No vector.")
	s := f.service()

	if err := s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := current(t, s); ok {
		t.Fatal("clustered while a Job waits for its vector")
	}

	if _, err := f.db.QueueEmbeds(t.Context(), model, f.now); err != nil {
		t.Fatal(err)
	}
	item, err := f.db.ClaimWorkItem(t.Context(), []string{store.EmbedKind}, f.now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.FailWorkItem(t.Context(), item.ID, "boom", f.now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := refresh(t, s)
	if want := [][]int64{backend, design}; !reflect.DeepEqual(members(got), want) {
		t.Errorf("clusters = %v, want %v without Job %d", members(got), want, failing)
	}
	if got.Total != 8 || got.Compared != 7 {
		t.Errorf("total %d compared %d, want 8 and 7", got.Total, got.Compared)
	}
}

// The backlog can drain between two looks, so that no look sees a Job waiting.
func TestFirstVectorsAfterAnEmptyResultDoNotWaitADay(t *testing.T) {
	f := newFixture(t)
	s := f.service()
	refresh(t, s)

	backend, design, _ := f.two()

	if got := refresh(t, s); !reflect.DeepEqual(members(got), [][]int64{backend, design}) {
		t.Errorf("clusters = %v, want %v and %v", members(got), backend, design)
	}
}

func TestBrokenDefaultRuleSet(t *testing.T) {
	f := newFixture(t)
	f.two()
	s := f.service()
	refresh(t, s)

	raw, err := sql.Open("sqlite", f.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	if _, err := raw.ExecContext(t.Context(),
		`INSERT INTO rule_sets (name, document, is_default) VALUES ('bad', '{}', 1)`); err != nil {
		t.Fatal(err)
	}
	// A Job that waits for its vector must not delay this answer.
	f.job("Engineer", "")

	got := refresh(t, s)
	if !got.Broken || got.Outdated || len(got.Clusters) != 0 {
		t.Errorf("snapshot = %+v, want broken", got)
	}

	// After the repair there is nothing to show until the next computation.
	if _, err := raw.ExecContext(t.Context(), `DELETE FROM rule_sets`); err != nil {
		t.Fatal(err)
	}
	if got, ok := current(t, s); ok {
		t.Errorf("after the repair = %+v, want nothing computed", got)
	}
}

// A vector of another model is no vector.
func TestOtherModelWaits(t *testing.T) {
	f := newFixture(t)
	f.two()
	s := f.service()
	s.Model = "next"
	if err := s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := current(t, s); ok {
		t.Error("clustered with the vectors of another model")
	}
}

func TestRecomputesOnARuleSetChangeAndDaily(t *testing.T) {
	f := newFixture(t)
	backend, design, _ := f.two()
	s := f.service()
	both := [][]int64{backend, design}
	refresh(t, s)

	id := f.ruleSet("mine", "designer")
	if got, _ := current(t, s); !got.Outdated {
		t.Error("not marked as outdated after the change")
	}
	if got := refresh(t, s); !reflect.DeepEqual(members(got), [][]int64{design}) || got.Outdated {
		t.Errorf("new default = %v", members(got))
	}

	if err := f.db.UpdateRuleSet(t.Context(), id, titleSet("mine", "golang")); err != nil {
		t.Fatal(err)
	}
	if got := refresh(t, s); !reflect.DeepEqual(members(got), [][]int64{backend}) {
		t.Errorf("changed default = %v", members(got))
	}

	// A new name does not change the result.
	computed := f.now
	if err := f.db.UpdateRuleSet(t.Context(), id, titleSet("renamed", "golang")); err != nil {
		t.Fatal(err)
	}
	more := f.embedded("Golang Lead", "", 1, 0, 0)
	f.now = computed.Add(23 * time.Hour)
	if got := refresh(t, s); !got.Computed.Equal(computed) {
		t.Error("computed again within a day")
	}
	f.now = computed.Add(24 * time.Hour)
	if got := refresh(t, s); !reflect.DeepEqual(members(got), [][]int64{append(slices.Clone(backend), more)}) {
		t.Errorf("after a day = %v", members(got))
	}

	// Without a Rule Set the result is every Job.
	if err := f.db.DeleteRuleSet(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	want := [][]int64{append(slices.Clone(backend), more), design}
	if got := refresh(t, s); !reflect.DeepEqual(members(got), want) {
		t.Errorf("default deleted = %v, want %v, first was %v", members(got), want, both)
	}
}

func TestClustersTheBestUpToTheCap(t *testing.T) {
	f := newFixture(t)
	backend, design, _ := f.two()
	s := f.service()
	s.Limit = 3

	got := refresh(t, s)

	// Without a Rule Set the newest Jobs come first: the loner and two designers.
	if want := [][]int64{design[1:]}; !reflect.DeepEqual(members(got), want) {
		t.Errorf("clusters = %v, want %v and nothing of %v", members(got), want, backend)
	}
	if got.Total != 7 || got.Compared != 3 {
		t.Errorf("total %d compared %d, want 7 and 3", got.Total, got.Compared)
	}
}

// A restart has no clusters in memory, and it makes the same ones again.
func TestDeterministic(t *testing.T) {
	f := newFixture(t)
	for i := range 30 {
		// Many equal distances, so that ties decide.
		v := [][]float32{{1, 0}, {0, 1}, {0.7071, 0.7071}}[i%3]
		f.embedded("Role "+strconv.Itoa(i%3), "alpha beta gamma delta epsilon", v...)
	}
	first := refresh(t, f.service())
	for range 3 {
		if got := refresh(t, f.service()); !reflect.DeepEqual(got, first) {
			t.Fatalf("got %+v, want %+v", got, first)
		}
	}
}

func TestRunStopsWithTheContext(t *testing.T) {
	f := newFixture(t)
	f.two()
	s := f.service()
	s.Interval = time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx)
	}()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		if _, ok := current(t, s); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Run computed no clusters")
		}
	}
	cancel()
	<-done
}

func TestARuleNameDoesNotOutdateTheClusters(t *testing.T) {
	f := newFixture(t)
	f.two()
	id := f.ruleSet("Main", "golang")
	s := f.service()
	refresh(t, s)

	renamed := titleSet("Main", "golang")
	renamed.Rules[0].Name = "Go only"
	if err := f.db.UpdateRuleSet(t.Context(), id, renamed); err != nil {
		t.Fatal(err)
	}

	if got, _ := current(t, s); got.Outdated {
		t.Error("a new Rule name outdated the clusters")
	}
}
