package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// leverJobs sends no limit, so Lever answers with the whole board.
func (c *Client) leverJobs(ctx context.Context, slug string) ([]Posting, error) {
	base := c.LeverURL
	if site, eu := strings.CutPrefix(slug, LeverEUPrefix); eu {
		base, slug = c.LeverEUURL, site
	}
	data, err := c.get(ctx, base+"/v0/postings/"+url.PathEscape(slug)+"?mode=json")
	if err != nil {
		return nil, err
	}
	var jobs []json.RawMessage
	if err := json.Unmarshal(data, &jobs); err != nil {
		return nil, fmt.Errorf("%w: decode board: %w", ErrIncomplete, err)
	}
	if jobs == nil {
		return nil, fmt.Errorf("%w: no postings array", ErrIncomplete)
	}
	out := make([]Posting, 0, len(jobs))
	for _, raw := range jobs {
		var j struct {
			ID    string `json:"id"`
			Title string `json:"text"`
			URL   string `json:"hostedUrl"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			return nil, fmt.Errorf("%w: decode job: %w", ErrIncomplete, err)
		}
		if j.ID == "" {
			return nil, fmt.Errorf("%w: job without id", ErrIncomplete)
		}
		out = append(out, Posting{ExternalID: j.ID, Title: j.Title, URL: j.URL, Payload: []byte(raw)})
	}
	return out, nil
}
