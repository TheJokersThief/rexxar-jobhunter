// Package ats fetches job postings from applicant tracking systems.
// It only does HTTP and decoding; it knows nothing about storage or queues.
package ats

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/useragent"
)

const (
	defaultMaxBytes   = 32 << 20
	defaultRetryAfter = 60 * time.Second
	defaultTimeout    = 30 * time.Second
)

var (
	// ErrTooLarge means the response body is over the size cap.
	ErrTooLarge = errors.New("ats: response body too large")
	// ErrIncomplete means the response does not look like the full board.
	ErrIncomplete = errors.New("ats: incomplete response")
	// ErrNotFound means the ATS answered HTTP 404.
	ErrNotFound = errors.New("ats: not found")
)

// Posting is one job from a board. Payload is the raw JSON or XML of the job
// element, byte for byte, so its content hash is stable.
type Posting struct {
	ExternalID string
	Title      string
	URL        string
	UpdatedAt  string
	Payload    []byte
}

// RateLimitedError reports an HTTP 429 and how long to wait.
type RateLimitedError struct{ After time.Duration }

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("ats: rate limited, retry after %s", e.After)
}

// statusError is an answer that is not a success.
type statusError struct {
	code int
	// challenge says that the site wants proof of a browser.
	challenge bool
}

func (e *statusError) Error() string { return fmt.Sprintf("ats: unexpected status %d", e.code) }

// Client talks to the public job board APIs.
type Client struct {
	HTTP       *http.Client // nil means a client with a 30s timeout
	BaseURL    string       // Greenhouse, for example https://boards-api.greenhouse.io
	LeverURL   string       // for example https://api.lever.co
	LeverEUURL string       // for example https://api.eu.lever.co
	AshbyURL   string       // for example https://api.ashbyhq.com
	// PersonioURL has "{slug}" where the slug goes, for example
	// https://{slug}.jobs.personio.de
	PersonioURL        string
	WorkableURL        string // for example https://apply.workable.com
	SmartRecruitersURL string // for example https://api.smartrecruiters.com
	// CareerSiteTransport reaches the career sites, which are on any domain. nil
	// means one that connects only to public addresses.
	CareerSiteTransport http.RoundTripper
	// Pace is the shortest time between the starts of two requests to a board
	// of one kind. A kind that is not in it has no wait.
	Pace     map[string]time.Duration
	MaxBytes int64 // zero means 32 MiB

	paceMu sync.Mutex
	next   map[string]time.Time

	robotsMu    sync.Mutex
	robotsCache map[string]cachedRobots // by host

	holdMu sync.Mutex
	held   map[string]hold // careers sites that refused, by host
}

// GreenhouseJobs fetches all postings of one board. It returns an error
// unless the response is complete.
func (c *Client) GreenhouseJobs(ctx context.Context, token string) ([]Posting, error) {
	data, err := c.get(ctx, c.BaseURL+"/v1/boards/"+url.PathEscape(token)+"/jobs?content=true")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Jobs []json.RawMessage `json:"jobs"`
		Meta *struct {
			Total *int `json:"total"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("ats: decode board: %w", err)
	}
	if resp.Jobs == nil {
		return nil, fmt.Errorf("%w: no jobs array", ErrIncomplete)
	}
	if resp.Meta != nil && resp.Meta.Total != nil && *resp.Meta.Total != len(resp.Jobs) {
		return nil, fmt.Errorf("%w: meta.total %d, got %d jobs", ErrIncomplete, *resp.Meta.Total, len(resp.Jobs))
	}
	out := make([]Posting, 0, len(resp.Jobs))
	for _, raw := range resp.Jobs {
		var j struct {
			ID        json.Number `json:"id"`
			Title     string      `json:"title"`
			URL       string      `json:"absolute_url"`
			UpdatedAt string      `json:"updated_at"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			return nil, fmt.Errorf("ats: decode job: %w", err)
		}
		if j.ID == "" {
			return nil, fmt.Errorf("%w: job without id", ErrIncomplete)
		}
		out = append(out, Posting{ExternalID: j.ID.String(), Title: j.Title, URL: j.URL, UpdatedAt: j.UpdatedAt, Payload: []byte(raw)})
	}
	return out, nil
}

// GreenhouseJobDetail fetches one job, including pay transparency data.
func (c *Client) GreenhouseJobDetail(ctx context.Context, token string, externalID string) ([]byte, error) {
	data, err := c.get(ctx, c.BaseURL+"/v1/boards/"+url.PathEscape(token)+"/jobs/"+url.PathEscape(externalID)+"?pay_transparency=true")
	if err != nil {
		return nil, err
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("%w: invalid JSON", ErrIncomplete)
	}
	return data, nil
}

// pace waits for the turn of a request to a board of this kind.
func (c *Client) pace(ctx context.Context, kind string) error {
	return c.paceEvery(ctx, kind, c.Pace[kind])
}

// paceEvery waits for the turn of a request. Requests with the same key are at
// least every apart.
func (c *Client) paceEvery(ctx context.Context, key string, every time.Duration) error {
	if every <= 0 {
		return nil
	}
	c.paceMu.Lock()
	at := time.Now()
	if c.next[key].After(at) {
		at = c.next[key]
	}
	if c.next == nil {
		c.next = map[string]time.Time{}
	}
	c.next[key] = at.Add(every)
	c.paceMu.Unlock()
	timer := time.NewTimer(time.Until(at))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// holdOff keeps the next request with this key at least this far from now.
func (c *Client) holdOff(key string, wait time.Duration) {
	if wait <= 0 {
		return
	}
	c.paceMu.Lock()
	defer c.paceMu.Unlock()
	if at := time.Now().Add(wait); at.After(c.next[key]) {
		if c.next == nil {
			c.next = map[string]time.Time{}
		}
		c.next[key] = at
	}
}

func (c *Client) maxBytes() int64 {
	if c.MaxBytes <= 0 {
		return defaultMaxBytes
	}
	return c.MaxBytes
}

func (c *Client) get(ctx context.Context, target string) ([]byte, error) {
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: defaultTimeout}
	}
	return c.getWith(ctx, hc, target)
}

func (c *Client) getWith(ctx context.Context, hc *http.Client, target string) ([]byte, error) {
	maxBytes := c.maxBytes()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", useragent.Value)
	observed := *hc
	observed.Transport = telemetry.Transport(hc.Transport)
	resp, err := observed.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	// AWS WAF can send its challenge with a status that reads as a success.
	// https://docs.aws.amazon.com/waf/latest/developerguide/waf-captcha-and-challenge-actions.html
	if resp.Header.Get("x-amzn-waf-action") == "challenge" {
		return nil, &statusError{code: resp.StatusCode, challenge: true}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		after := defaultRetryAfter
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			after = time.Duration(s) * time.Second
		}
		return nil, &RateLimitedError{After: after}
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &statusError{code: resp.StatusCode, challenge: resp.Header.Get("cf-mitigated") == "challenge"}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}
