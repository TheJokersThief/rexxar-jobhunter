package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
)

var (
	// The characters leave no room for a path separator or a dot segment.
	accountSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,99}$`)
	shortcode   = regexp.MustCompile(`^[A-Za-z0-9]+$`)
)

// AccountSlug says that slug can name a Workable account or a SmartRecruiters
// company. Both ignore case, so it is in lower case.
func AccountSlug(slug string) bool { return accountSlug.MatchString(slug) }

// workableJobs reads the widget of the careers page, which has the whole board
// with the descriptions in one response.
func (c *Client) workableJobs(ctx context.Context, slug string) ([]Posting, error) {
	if !AccountSlug(slug) {
		return nil, fmt.Errorf("ats: %q is not a Workable account", slug)
	}
	if err := c.pace(ctx, "workable"); err != nil {
		return nil, err
	}
	data, err := c.get(ctx, c.WorkableURL+"/api/v1/widget/accounts/"+slug+"?details=true")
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
	seen := map[string]bool{}
	for _, raw := range resp.Jobs {
		var j struct {
			Code  string `json:"shortcode"`
			Title string `json:"title"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			return nil, fmt.Errorf("%w: decode job: %w", ErrIncomplete, err)
		}
		if !shortcode.MatchString(j.Code) || seen[j.Code] {
			return nil, fmt.Errorf("%w: job without its own shortcode", ErrIncomplete)
		}
		seen[j.Code] = true
		// Built here, so that the board cannot choose where a link goes.
		out = append(out, Posting{ExternalID: j.Code, Title: j.Title, URL: "https://apply.workable.com/j/" + j.Code, Payload: []byte(raw)})
	}
	return out, nil
}
