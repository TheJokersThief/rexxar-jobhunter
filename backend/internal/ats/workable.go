package ats

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	// The widget repeats a job once for each of its locations.
	repeats := map[string][]json.RawMessage{}
	for _, raw := range resp.Jobs {
		var j struct {
			Code  string `json:"shortcode"`
			Title string `json:"title"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			return nil, fmt.Errorf("%w: decode job: %w", ErrIncomplete, err)
		}
		if !shortcode.MatchString(j.Code) {
			return nil, fmt.Errorf("%w: job without a shortcode", ErrIncomplete)
		}
		if repeats[j.Code] == nil {
			// Built here, so that the board cannot choose where a link goes.
			out = append(out, Posting{ExternalID: j.Code, Title: j.Title, URL: "https://apply.workable.com/j/" + j.Code})
		}
		repeats[j.Code] = append(repeats[j.Code], raw)
	}
	for i, p := range out {
		if out[i].Payload, err = mergeLocations(repeats[p.ExternalID]); err != nil {
			return nil, fmt.Errorf("%w: shortcode %s: %w", ErrIncomplete, p.ExternalID, err)
		}
	}
	return out, nil
}

// mergeLocations makes one job from the entries that share a shortcode. The
// entries must differ only in their location.
func mergeLocations(entries []json.RawMessage) ([]byte, error) {
	if len(entries) == 1 {
		return entries[0], nil
	}
	var job map[string]json.RawMessage
	var rest []byte
	var locations []json.RawMessage
	seen := map[string]bool{}
	for _, raw := range entries {
		var fields map[string]json.RawMessage
		var place struct {
			City      string            `json:"city"`
			State     string            `json:"state"`
			Country   string            `json:"country"`
			Locations []json.RawMessage `json:"locations"`
		}
		if err := errors.Join(json.Unmarshal(raw, &fields), json.Unmarshal(raw, &place)); err != nil {
			return nil, err
		}
		if len(place.Locations) == 0 {
			one, err := json.Marshal(map[string]string{"city": place.City, "region": place.State, "country": place.Country})
			if err != nil {
				return nil, err
			}
			place.Locations = []json.RawMessage{one}
		}
		for _, l := range place.Locations {
			var b bytes.Buffer
			if err := json.Compact(&b, l); err != nil {
				return nil, err
			}
			if !seen[b.String()] {
				seen[b.String()] = true
				locations = append(locations, l)
			}
		}
		first := job == nil
		if first {
			job = maps.Clone(fields)
		}
		for _, k := range []string{"city", "state", "country", "locations"} {
			delete(fields, k)
		}
		other, err := json.Marshal(fields)
		if err != nil {
			return nil, err
		}
		if first {
			rest = other
		} else if !bytes.Equal(rest, other) {
			return nil, errors.New("two different jobs")
		}
	}
	all, err := json.Marshal(locations)
	if err != nil {
		return nil, err
	}
	job["locations"] = all
	return json.Marshal(job)
}
