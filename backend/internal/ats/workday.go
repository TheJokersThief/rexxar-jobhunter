package ats

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// workdayPage is the largest page that the endpoint gives.
	workdayPage = 20
	// workdayCap is the total that the endpoint is known to stop at. A board
	// that states it can have more postings than the list gives.
	workdayCap = 2000
)

var (
	workdayTenant = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	workdayHost   = regexp.MustCompile(`^wd[1-9][0-9]{0,2}$`)
	workdaySite   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
)

// WorkdayBoard names one careers site of one Workday tenant.
type WorkdayBoard struct{ Tenant, Host, Site string }

// ParseWorkdaySlug reads a slug such as "acme/wd5/Careers": the tenant, the
// Workday host and the site. It says false unless each part is valid.
func ParseWorkdaySlug(slug string) (WorkdayBoard, bool) {
	parts := strings.Split(slug, "/")
	if len(parts) != 3 || !workdayTenant.MatchString(parts[0]) || !workdayHost.MatchString(parts[1]) ||
		!workdaySite.MatchString(parts[2]) {
		return WorkdayBoard{}, false
	}
	return WorkdayBoard{Tenant: parts[0], Host: parts[1], Site: parts[2]}, true
}

// workdayPath says that path is the path of one posting, and cannot lead away
// from the posting it names.
func workdayPath(path string) bool {
	if !strings.HasPrefix(path, "/job/") || strings.ContainsAny(path, "?#\\") {
		return false
	}
	for segment := range strings.SplitSeq(path[1:], "/") {
		decoded, err := url.PathUnescape(segment)
		if err != nil || decoded == "" || decoded == "." || decoded == ".." || strings.ContainsAny(decoded, "/\\") {
			return false
		}
	}
	return true
}

// workdayBase returns the address of the careers site and of its endpoint.
func (c *Client) workdayBase(slug string) (site, api string, err error) {
	b, ok := ParseWorkdaySlug(slug)
	if !ok {
		return "", "", fmt.Errorf("ats: %q is not a Workday slug", slug)
	}
	base := strings.NewReplacer("{tenant}", b.Tenant, "{host}", b.Host).Replace(c.WorkdayURL)
	return "https://" + b.Tenant + "." + b.Host + ".myworkdayjobs.com/" + b.Site,
		base + "/wday/cxs/" + b.Tenant + "/" + b.Site, nil
}

// workdayDo sends one request, at the Workday pace. After a challenge or a limit
// it sends nothing to any Workday board for a long time: all of them are one
// service, and a first read has a request waiting for each Job.
func (c *Client) workdayDo(ctx context.Context, method, target string, body []byte) ([]byte, error) {
	if err := c.pace(ctx, "workday"); err != nil {
		return nil, err
	}
	// This comes after the wait, so that a request which waited sees a limit.
	c.paceMu.Lock()
	wait := time.Until(c.blocked["workday"])
	c.paceMu.Unlock()
	if wait > 0 {
		return nil, &RateLimitedError{After: wait}
	}
	data, err := c.do(ctx, method, target, body)
	var limited *RateLimitedError
	if errors.As(err, &limited) {
		limited.After = max(limited.After, challengeBackoff)
		c.paceMu.Lock()
		if c.blocked == nil {
			c.blocked = map[string]time.Time{}
		}
		c.blocked["workday"] = time.Now().Add(limited.After)
		c.paceMu.Unlock()
	}
	return data, err
}

// workdayJobs reads every page of the list that the careers site itself uses.
// The payload has only the fields that stay the same: the list also says how
// many days ago each posting was made.
func (c *Client) workdayJobs(ctx context.Context, slug string) ([]Posting, error) {
	site, api, err := c.workdayBase(slug)
	if err != nil {
		return nil, err
	}
	var out []Posting
	var size int64
	seen := map[string]bool{}
	total, listed := 0, 0
	for offset := 0; offset == 0 || offset < total; offset += workdayPage {
		body := fmt.Appendf(nil, `{"appliedFacets":{},"limit":%d,"offset":%d,"searchText":""}`, workdayPage, offset)
		data, err := c.workdayDo(ctx, http.MethodPost, api+"/jobs", body)
		if err != nil {
			return nil, err
		}
		if size += int64(len(data)); size > c.maxBytes() {
			return nil, ErrTooLarge
		}
		var page struct {
			Total    *int `json:"total"`
			Postings []struct {
				Title         string `json:"title"`
				ExternalPath  string `json:"externalPath"`
				LocationsText string `json:"locationsText"`
			} `json:"jobPostings"`
		}
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, fmt.Errorf("%w: decode board: %w", ErrIncomplete, err)
		}
		if page.Total == nil || page.Postings == nil {
			return nil, fmt.Errorf("%w: not a posting list", ErrIncomplete)
		}
		// Only the first page states the total. The others can say 0.
		if offset == 0 {
			if total = *page.Total; total >= workdayCap {
				return nil, fmt.Errorf("%w: %d postings or more, which the list may not give", ErrTooLarge, workdayCap)
			}
		} else if *page.Total != 0 && *page.Total != total {
			return nil, fmt.Errorf("%w: the board changed during the read", ErrIncomplete)
		}
		if len(page.Postings) == 0 {
			break
		}
		listed += len(page.Postings)
		for _, p := range page.Postings {
			if !workdayPath(p.ExternalPath) || seen[p.ExternalPath] {
				return nil, fmt.Errorf("%w: job without its own path", ErrIncomplete)
			}
			seen[p.ExternalPath] = true
			payload, err := json.Marshal(p)
			if err != nil {
				return nil, err
			}
			out = append(out, Posting{ExternalID: p.ExternalPath, Title: p.Title, URL: site + p.ExternalPath, Payload: payload})
		}
	}
	if listed != total {
		return nil, fmt.Errorf("%w: got %d of %d postings", ErrIncomplete, listed, total)
	}
	return out, nil
}

func (c *Client) workdayDetail(ctx context.Context, slug, path string) ([]byte, error) {
	_, api, err := c.workdayBase(slug)
	if err != nil {
		return nil, err
	}
	if !workdayPath(path) {
		return nil, fmt.Errorf("ats: %q is not a Workday posting", path)
	}
	data, err := c.workdayDo(ctx, http.MethodGet, api+path, nil)
	if err != nil {
		return nil, err
	}
	// The rest of the answer is about the page, not the posting.
	var resp struct {
		Info json.RawMessage `json:"jobPostingInfo"`
	}
	if err := json.Unmarshal(data, &resp); err != nil || len(resp.Info) == 0 || resp.Info[0] != '{' {
		return nil, fmt.Errorf("%w: not a posting", ErrIncomplete)
	}
	return resp.Info, nil
}
