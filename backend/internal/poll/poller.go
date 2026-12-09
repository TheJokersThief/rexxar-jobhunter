// Package poll holds the work-item handlers that fetch a job board and write
// the result to the store.
package poll

import (
	"context"
	"encoding/json"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// greenhouseHost is the host that the queue rate-limits Greenhouse items by.
const greenhouseHost = "boards-api.greenhouse.io"

// Poller handles `poll` work items.
type Poller struct {
	Store *store.Store
	ATS   *ats.Client
	Now   func() time.Time
}

// NewPoller returns a Poller that uses the real clock.
func NewPoller(s *store.Store, c *ats.Client) *Poller {
	return &Poller{Store: s, ATS: c, Now: time.Now}
}

type companyPayload struct {
	CompanyID int64 `json:"company_id"`
	// JobID is set on detail items, which name a Job instead of a Company.
	JobID int64 `json:"job_id"`
}

// HostOf returns the host an item calls, for per-host limits. It returns an
// empty string when the item or its Company cannot be read.
func (p *Poller) HostOf(item store.WorkItem) string {
	var pl companyPayload
	if err := json.Unmarshal([]byte(item.Payload), &pl); err != nil {
		return ""
	}
	ctx := context.Background()
	if pl.CompanyID == 0 {
		job, err := p.Store.GetJob(ctx, pl.JobID)
		if err != nil {
			return ""
		}
		pl.CompanyID = job.CompanyID
	}
	c, err := p.Store.GetCompany(ctx, pl.CompanyID)
	if err != nil || c.ATSKind != store.Greenhouse {
		return ""
	}
	return greenhouseHost
}
