package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
)

const (
	smartRecruitersPage = 100
	// maxPostings is far above the largest boards. It bounds the requests that
	// one response can ask for.
	maxPostings = 10000
)

var postingID = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// smartRecruitersJobs reads every page of the list. An unknown company has an
// empty list, as a company without postings does.
func (c *Client) smartRecruitersJobs(ctx context.Context, slug string) ([]Posting, error) {
	if !AccountSlug(slug) {
		return nil, fmt.Errorf("ats: %q is not a SmartRecruiters company", slug)
	}
	var out []Posting
	var size int64
	seen := map[string]bool{}
	total := -1
	for total < 0 || len(out) < total {
		data, err := c.smartRecruitersGet(ctx, slug+"/postings?limit="+strconv.Itoa(smartRecruitersPage)+
			"&offset="+strconv.Itoa(len(out)))
		if err != nil {
			return nil, err
		}
		if size += int64(len(data)); size > c.maxBytes() {
			return nil, ErrTooLarge
		}
		var page struct {
			Total   *int              `json:"totalFound"`
			Content []json.RawMessage `json:"content"`
		}
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, fmt.Errorf("%w: decode board: %w", ErrIncomplete, err)
		}
		if page.Total == nil || page.Content == nil {
			return nil, fmt.Errorf("%w: not a posting list", ErrIncomplete)
		}
		if total >= 0 && *page.Total != total {
			return nil, fmt.Errorf("%w: the board changed during the read", ErrIncomplete)
		}
		if total = *page.Total; total > maxPostings {
			return nil, ErrTooLarge
		}
		if len(page.Content) == 0 && len(out) < total {
			return nil, fmt.Errorf("%w: got %d of %d postings", ErrIncomplete, len(out), total)
		}
		for _, raw := range page.Content {
			var j struct {
				ID    string `json:"id"`
				Title string `json:"name"`
			}
			if err := json.Unmarshal(raw, &j); err != nil {
				return nil, fmt.Errorf("%w: decode job: %w", ErrIncomplete, err)
			}
			if !postingID.MatchString(j.ID) || seen[j.ID] {
				return nil, fmt.Errorf("%w: job without its own id", ErrIncomplete)
			}
			seen[j.ID] = true
			payload, err := withoutPeople(raw)
			if err != nil {
				return nil, err
			}
			out = append(out, Posting{
				ExternalID: j.ID,
				Title:      j.Title,
				URL:        "https://jobs.smartrecruiters.com/" + slug + "/" + j.ID,
				Payload:    payload,
			})
		}
	}
	if len(out) != total {
		return nil, fmt.Errorf("%w: got %d of %d postings", ErrIncomplete, len(out), total)
	}
	return out, nil
}

func (c *Client) smartRecruitersDetail(ctx context.Context, slug, id string) ([]byte, error) {
	if !AccountSlug(slug) || !postingID.MatchString(id) {
		return nil, fmt.Errorf("ats: %q of %q is not a SmartRecruiters posting", id, slug)
	}
	data, err := c.smartRecruitersGet(ctx, slug+"/postings/"+id)
	if err != nil {
		return nil, err
	}
	var posting struct {
		JobAd map[string]any `json:"jobAd"`
	}
	if err := json.Unmarshal(data, &posting); err != nil || posting.JobAd == nil {
		return nil, fmt.Errorf("%w: not a posting", ErrIncomplete)
	}
	return withoutPeople(data)
}

func (c *Client) smartRecruitersGet(ctx context.Context, path string) ([]byte, error) {
	if err := c.pace(ctx, "smartrecruiters"); err != nil {
		return nil, err
	}
	return c.get(ctx, c.SmartRecruitersURL+"/v1/companies/"+path)
}

// withoutPeople drops the name of the person who made the posting, which the
// service has no use for, and "ref", which repeats the request. The result has
// its keys in order, so its content hash is stable.
func withoutPeople(raw []byte) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("%w: decode posting: %w", ErrIncomplete, err)
	}
	delete(fields, "creator")
	delete(fields, "ref")
	return json.Marshal(fields)
}
