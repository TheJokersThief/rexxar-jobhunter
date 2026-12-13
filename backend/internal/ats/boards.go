package ats

import (
	"context"
	"fmt"
	"strings"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

// LeverEUPrefix starts the slug of a Lever board that is on the EU host. A
// Lever slug cannot contain ":".
const LeverEUPrefix = "eu:"

// Jobs fetches all postings of one board. kind is "greenhouse", "lever",
// "ashby", "personio", "workable", "smartrecruiters", "teamtailor" or
// "careers". It returns an error unless the response is complete.
func (c *Client) Jobs(ctx context.Context, kind, slug string) ([]Posting, error) {
	ctx = telemetry.WithBoard(ctx, kind, slug, Host(kind, slug))
	switch kind {
	case "greenhouse":
		return c.GreenhouseJobs(ctx, slug)
	case "lever":
		return c.leverJobs(ctx, slug)
	case "ashby":
		return c.ashbyJobs(ctx, slug)
	case "personio":
		return c.personioJobs(ctx, slug)
	case "workable":
		return c.workableJobs(ctx, slug)
	case "smartrecruiters":
		return c.smartRecruitersJobs(ctx, slug)
	case "teamtailor":
		return c.teamtailorJobs(ctx, slug)
	case "careers":
		return c.careersJobs(ctx, slug)
	}
	return nil, fmt.Errorf("ats: no fetcher for kind %s", kind)
}

// Detail fetches what the list of a board does not have about one posting.
// Only the kinds of NeedsDetail have it.
func (c *Client) Detail(ctx context.Context, kind, slug, externalID string) ([]byte, error) {
	ctx = telemetry.WithBoard(ctx, kind, slug, Host(kind, slug))
	switch kind {
	case "greenhouse":
		return c.GreenhouseJobDetail(ctx, slug, externalID)
	case "smartrecruiters":
		return c.smartRecruitersDetail(ctx, slug, externalID)
	case "careers":
		return c.careersDetail(ctx, slug, externalID)
	}
	return nil, fmt.Errorf("ats: no detail fetcher for kind %s", kind)
}

// NeedsDetail says that a board of this kind needs a request for each Job. The
// others send all of it in the list.
func NeedsDetail(kind string) bool {
	return kind == "greenhouse" || kind == "smartrecruiters" || kind == "careers"
}

// Host returns the public host that serves a board, or an empty string for an
// unknown kind.
func Host(kind, slug string) string {
	switch kind {
	case "greenhouse":
		return "boards-api.greenhouse.io"
	case "lever":
		if strings.HasPrefix(slug, LeverEUPrefix) {
			return "api.eu.lever.co"
		}
		return "api.lever.co"
	case "ashby":
		return "api.ashbyhq.com"
	case "personio":
		// Each company has its own subdomain of one service, so all of them
		// share one limit.
		return "jobs.personio.de"
	case "workable":
		return "apply.workable.com"
	case "smartrecruiters":
		return "api.smartrecruiters.com"
	case "teamtailor":
		// One service serves every career site, whatever its domain.
		return "teamtailor.com"
	case "careers":
		host, _, _ := strings.Cut(slug, "/")
		return host
	}
	return ""
}
