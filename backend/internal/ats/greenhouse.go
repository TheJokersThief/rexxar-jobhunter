// Package ats fetches job postings from applicant tracking systems.
// It only does HTTP and decoding; it knows nothing about storage or queues.
package ats

import (
	"bytes"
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

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/useragent"
)

const (
	defaultMaxBytes   = 32 << 20
	defaultRetryAfter = 60 * time.Second
	defaultTimeout    = 30 * time.Second
	// A bot challenge is not a short limit. More requests soon make it worse.
	challengeBackoff = 6 * time.Hour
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
	// WorkdayURL has "{tenant}" and "{host}" where those parts of the slug go,
	// for example https://{tenant}.{host}.myworkdayjobs.com
	WorkdayURL string
	// Pace is the shortest time between the starts of two requests to a board
	// of one kind. A kind that is not in it has no wait.
	Pace     map[string]time.Duration
	MaxBytes int64 // zero means 32 MiB

	paceMu sync.Mutex
	next   map[string]time.Time
	// blocked is when requests to a kind of board can start again.
	blocked map[string]time.Time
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
	every := c.Pace[kind]
	if every <= 0 {
		return nil
	}
	c.paceMu.Lock()
	at := time.Now()
	if c.next[kind].After(at) {
		at = c.next[kind]
	}
	if c.next == nil {
		c.next = map[string]time.Time{}
	}
	c.next[kind] = at.Add(every)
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

func (c *Client) maxBytes() int64 {
	if c.MaxBytes <= 0 {
		return defaultMaxBytes
	}
	return c.MaxBytes
}

func (c *Client) get(ctx context.Context, target string) ([]byte, error) {
	return c.do(ctx, http.MethodGet, target, nil)
}

// do sends one request. A body is JSON.
func (c *Client) do(ctx context.Context, method, target string, body []byte) ([]byte, error) {
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: defaultTimeout}
	}
	maxBytes := c.maxBytes()
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", useragent.Value)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	// https://developers.cloudflare.com/cloudflare-challenges/challenge-types/challenge-pages/detect-response/
	if resp.Header.Get("Cf-Mitigated") == "challenge" {
		return nil, &RateLimitedError{After: challengeBackoff}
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
		return nil, fmt.Errorf("ats: unexpected status %d", resp.StatusCode)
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
