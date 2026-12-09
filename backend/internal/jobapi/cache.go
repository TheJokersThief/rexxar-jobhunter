package jobapi

import (
	"sync"
	"time"
)

const (
	// Ages move with the clock, so a result is not kept for long.
	cacheTTL = 10 * time.Minute
	// The editor preview asks for a new result after each edit.
	maxEntries = 16
	// A cell is one Rule of one Job, or the Job itself: some tens of bytes.
	maxCells = 4_000_000
)

// ranked is one Job of a sorted result.
type ranked struct {
	id    int64
	score int
	// matches has one byte for each Rule: the outcome, and the applied bit.
	matches []byte
}

type result struct {
	key     string
	version int64
	made    time.Time
	jobs    []ranked
	cells   int
}

// cache holds sorted results, the one used last at the end. It is only an
// optimization: a miss computes the result again.
type cache struct {
	mu      sync.Mutex
	results []*result
}

func (c *cache) get(key string, version int64, now time.Time) ([]ranked, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, r := range c.results {
		if r.key == key && r.version == version && now.Sub(r.made) < cacheTTL {
			c.results = append(append(c.results[:i:i], c.results[i+1:]...), r)
			return r.jobs, true
		}
	}
	return nil, false
}

// put adds a result and drops the ones that are out of date, then the ones that
// were not used for the longest time.
func (c *cache) put(r *result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := make([]*result, 0, len(c.results)+1)
	cells := r.cells
	for _, old := range c.results {
		if old.key != r.key && old.version >= r.version && r.made.Sub(old.made) < cacheTTL {
			kept = append(kept, old)
			cells += old.cells
		}
	}
	kept = append(kept, r)
	for len(kept) > 0 && (len(kept) > maxEntries || cells > maxCells) {
		cells -= kept[0].cells
		kept = kept[1:]
	}
	c.results = kept
}
