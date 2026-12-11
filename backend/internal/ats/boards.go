package ats

import (
	"context"
	"fmt"
	"strings"
)

// LeverEUPrefix starts the slug of a Lever board that is on the EU host. A
// Lever slug cannot contain ":".
const LeverEUPrefix = "eu:"

// Jobs fetches all postings of one board. kind is "greenhouse", "lever",
// "ashby" or "personio". It returns an error unless the response is complete.
func (c *Client) Jobs(ctx context.Context, kind, slug string) ([]Posting, error) {
	switch kind {
	case "greenhouse":
		return c.GreenhouseJobs(ctx, slug)
	case "lever":
		return c.leverJobs(ctx, slug)
	case "ashby":
		return c.ashbyJobs(ctx, slug)
	case "personio":
		return c.personioJobs(ctx, slug)
	}
	return nil, fmt.Errorf("ats: no fetcher for kind %s", kind)
}

// Host returns the public API host that serves a board, or an empty string for
// an unknown kind.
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
	}
	return ""
}
