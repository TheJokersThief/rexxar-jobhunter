package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

func (c *Client) ashbyJobs(ctx context.Context, slug string) ([]Posting, error) {
	data, err := c.get(ctx, c.AshbyURL+"/posting-api/job-board/"+url.PathEscape(slug)+"?includeCompensation=true")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Jobs []json.RawMessage `json:"jobs"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("%w: decode board: %w", ErrIncomplete, err)
	}
	if resp.Jobs == nil {
		return nil, fmt.Errorf("%w: no jobs array", ErrIncomplete)
	}
	out := make([]Posting, 0, len(resp.Jobs))
	for _, raw := range resp.Jobs {
		var j struct {
			ID     string `json:"id"`
			Title  string `json:"title"`
			URL    string `json:"jobUrl"`
			Listed *bool  `json:"isListed"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			return nil, fmt.Errorf("%w: decode job: %w", ErrIncomplete, err)
		}
		if j.ID == "" {
			return nil, fmt.Errorf("%w: job without id", ErrIncomplete)
		}
		// The company does not show an unlisted posting on its board.
		if j.Listed != nil && !*j.Listed {
			continue
		}
		out = append(out, Posting{ExternalID: j.ID, Title: j.Title, URL: j.URL, Payload: []byte(raw)})
	}
	return out, nil
}
