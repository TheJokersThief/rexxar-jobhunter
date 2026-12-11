// Package cluster groups the Jobs of the default Rule Set's result by the
// similarity of their vectors. The clusters are derived data: they are kept in
// memory and computed again after a restart. It only runs when embeddings are
// on.
package cluster

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"google.golang.org/protobuf/proto"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Cap is the most Jobs that are compared. Their distances take about 50 MB.
const Cap = 5000

const (
	maxAge      = 24 * time.Hour
	defaultLook = 10 * time.Second
)

// Cluster is one group of similar Jobs.
type Cluster struct {
	// Terms are the words that set the cluster apart, the most distinctive first.
	Terms []string
	// Jobs are in the order of the Rule Set's result.
	Jobs []int64
}

// Snapshot is the result of one computation.
type Snapshot struct {
	// Clusters holds the largest first.
	Clusters []Cluster
	// Total is the number of Jobs of the result, and Compared the number of
	// them that have a vector and are within the cap.
	Total    int
	Compared int
	Computed time.Time
	// Outdated says that the default Rule Set changed after the computation.
	Outdated bool
	// Broken says that the default Rule Set does not load, so there is no result
	// to cluster.
	Broken bool

	// ruleSet identifies the Rules that gave the result, and version the data
	// that was read.
	ruleSet string
	version int64
}

// Service keeps the clusters up to date.
type Service struct {
	Store *store.Store
	// Model names the vectors to compare.
	Model string
	// Result returns the ids of the Jobs that the default Rule Set keeps, the
	// best first.
	Result func(ctx context.Context) ([]int64, error)
	// MinSimilarity is the lowest mean cosine similarity at which two groups
	// are joined. A group with fewer than MinSize Jobs is no cluster.
	MinSimilarity float64
	MinSize       int
	// Limit is the most Jobs to compare. Zero means Cap.
	Limit int
	// Interval is the time between two looks. Zero means 10 seconds.
	Interval time.Duration
	// Now is the clock. Nil means time.Now.
	Now func() time.Time

	mu       sync.RWMutex
	snapshot *Snapshot
}

// Run computes the clusters when they are due, until ctx ends. A failure is
// logged and tried again.
func (s *Service) Run(ctx context.Context) {
	interval := s.Interval
	if interval <= 0 {
		interval = defaultLook
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.Refresh(ctx); err != nil && ctx.Err() == nil {
			slog.Error("cluster jobs", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Current returns the last computed clusters. It reports false when there is
// nothing to show: before the first computation, and between the repair of a
// default Rule Set that did not load and the next computation.
func (s *Service) Current(ctx context.Context) (Snapshot, bool, error) {
	last := s.last()
	if last == nil {
		return Snapshot{}, false, nil
	}
	key, _, err := s.ruleSet(ctx)
	if err != nil {
		return Snapshot{}, false, err
	}
	out := *last
	out.Outdated = key != last.ruleSet
	if out.Broken && out.Outdated {
		return Snapshot{}, false, nil
	}
	return out, true, nil
}

// Refresh computes the clusters if there are none, if they are a day old or if
// the default Rule Set changed. It does nothing while Jobs wait for a vector.
// Only one goroutine at a time may call it.
func (s *Service) Refresh(ctx context.Context) error {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	key, broken, err := s.ruleSet(ctx)
	if err != nil {
		return err
	}
	// The version is read first, so a write during the computation counts as a
	// change at the next look.
	version, err := s.Store.DataVersion(ctx)
	if err != nil {
		return err
	}
	last := s.last()
	// After a computation that had nothing to compare, the first vectors must
	// not wait a day. They can arrive between two looks.
	empty := last != nil && !last.Broken && last.Compared == 0
	due := last == nil || last.ruleSet != key || now().Sub(last.Computed) >= maxAge ||
		empty && last.version != version
	if !due {
		return nil
	}
	// There is no result to compute, so no vector is worth a wait.
	if broken {
		s.set(&Snapshot{ruleSet: key, Computed: now(), Broken: true})
		return nil
	}
	waiting, err := s.Store.EmbedsWaiting(ctx, s.Model)
	if err != nil {
		return err
	}
	if waiting {
		if empty {
			// An empty answer would be wrong now, so it is forgotten.
			s.set(nil)
		}
		return nil
	}
	started := time.Now()
	ctx, op := telemetry.Start(ctx, "cluster jobs", "rexxar.cluster.duration", nil)
	next, err := s.compute(ctx)
	op.Done(ctx, err)
	if err != nil {
		return err
	}
	next.ruleSet, next.version, next.Computed = key, version, now()
	s.set(next)
	slog.Info("clustered jobs", "jobs", next.Compared, "clusters", len(next.Clusters),
		"seconds", time.Since(started).Seconds())
	return nil
}

func (s *Service) last() *Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot
}

func (s *Service) set(snapshot *Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshot = snapshot
}

// ruleSet identifies the Rules of the default Rule Set. Its name and the names
// of the Rules do not change the result, so they are not part of that.
func (s *Service) ruleSet(ctx context.Context) (key string, broken bool, err error) {
	saved, err := s.Store.GetDefaultRuleSet(ctx)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return "none", false, nil
	case errors.Is(err, store.ErrInvalidRuleSet), err == nil && rules.Validate(saved.RuleSet) != nil:
		return "broken", true, nil
	case err != nil:
		return "", false, err
	}
	unnamed := &rulesv1.RuleSet{}
	for _, rule := range saved.RuleSet.GetRules() {
		clone := proto.CloneOf(rule)
		clone.Name = ""
		unnamed.Rules = append(unnamed.Rules, clone)
	}
	content, err := proto.MarshalOptions{Deterministic: true}.Marshal(unnamed)
	if err != nil {
		return "", false, fmt.Errorf("encode rule set: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(content)), false, nil
}

func (s *Service) compute(ctx context.Context) (*Snapshot, error) {
	result, err := s.Result(ctx)
	if err != nil {
		return nil, fmt.Errorf("default result: %w", err)
	}
	ids, vectors, err := s.vectors(ctx, result)
	if err != nil {
		return nil, err
	}
	grouped, err := group(ctx, vectors, s.MinSimilarity, s.MinSize)
	if err != nil {
		return nil, err
	}

	rank := make(map[int64]int, len(result))
	for i, id := range result {
		rank[id] = i
	}
	out := &Snapshot{Total: len(result), Compared: len(ids), Clusters: make([]Cluster, len(grouped))}
	clusterOf := make(map[int64]int, len(ids))
	for i, members := range grouped {
		for _, m := range members {
			out.Clusters[i].Jobs = append(out.Clusters[i].Jobs, ids[m])
			clusterOf[ids[m]] = i
		}
		slices.SortFunc(out.Clusters[i].Jobs, func(a, b int64) int { return rank[a] - rank[b] })
	}
	if len(grouped) == 0 {
		return out, nil
	}

	// The first read finds what each Company repeats, and the second leaves it out.
	repeated := newBoilerplate()
	err = s.Store.EachJobText(ctx, ids, func(_, company int64, _, description string) {
		repeated.count(company, description)
	})
	if err != nil {
		return nil, err
	}
	words := newLabeler(len(grouped))
	err = s.Store.EachJobText(ctx, ids, func(id, company int64, title, description string) {
		c, ok := clusterOf[id]
		if !ok {
			c = -1
		}
		words.add(c, title, repeated.strip(company, description))
	})
	if err != nil {
		return nil, err
	}
	for i := range out.Clusters {
		out.Clusters[i].Terms = words.terms(i, len(out.Clusters[i].Jobs))
	}
	return out, nil
}

// vectors returns the first Jobs of the result that have a vector, up to the
// limit, by id. The order by id makes ties fall the same way each time.
func (s *Service) vectors(ctx context.Context, result []int64) ([]int64, [][]float32, error) {
	limit := s.Limit
	if limit <= 0 {
		limit = Cap
	}
	embedded, err := s.Store.EmbeddedJobs(ctx, s.Model)
	if err != nil {
		return nil, nil, err
	}
	// at is the place of each chosen Job, and -1 until the ids are in order.
	at := make(map[int64]int, min(limit, len(result)))
	var ids []int64
	for _, id := range result {
		if len(ids) == limit {
			break
		}
		if embedded[id] {
			at[id] = -1
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for i, id := range ids {
		at[id] = i
	}
	vectors := make([][]float32, len(ids))
	err = s.Store.EachVector(ctx, s.Model, store.JobFilter{}, func(id int64, v []float32) {
		if i, ok := at[id]; ok {
			vectors[i] = v
		}
	})
	if err != nil {
		return nil, nil, err
	}
	// A Job can leave the result between the two reads.
	kept := 0
	for i, v := range vectors {
		if v != nil {
			ids[kept], vectors[kept] = ids[i], v
			kept++
		}
	}
	return ids[:kept], vectors[:kept], nil
}
