package ats

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// One DNS label in lower case. It leaves no way to name another host.
var personioSlug = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

var personioID = regexp.MustCompile(`^[0-9]+$`)

// PersonioSlug says that slug can be the subdomain of a Personio job board.
func PersonioSlug(slug string) bool { return personioSlug.MatchString(slug) }

type personioPosting struct {
	Posting
	// hasText says that the posting has description text in the language that
	// was asked for.
	hasText bool
}

// personioJobs asks for the English texts. Personio sends a posting that has
// none with empty descriptions, so such a posting is taken from the feed in the
// Company's default language instead.
func (c *Client) personioJobs(ctx context.Context, slug string) ([]Posting, error) {
	if !PersonioSlug(slug) {
		return nil, fmt.Errorf("ats: %q is not a Personio slug", slug)
	}
	// The .de and .com domains serve the same boards.
	target := strings.Replace(c.PersonioURL, "{slug}", slug, 1) + "/xml"
	english, err := c.personioFeed(ctx, target+"?language=en", slug)
	if err != nil {
		return nil, err
	}
	out := make([]Posting, len(english))
	var missing []int
	for i, p := range english {
		out[i] = p.Posting
		if !p.hasText {
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	// A failure here fails the Poll. Keeping the empty text would make a new
	// Snapshot now and another one at the next good Poll.
	other, err := c.personioFeed(ctx, target, slug)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Posting, len(other))
	for _, p := range other {
		if p.hasText {
			byID[p.ExternalID] = p.Posting
		}
	}
	for _, i := range missing {
		if p, ok := byID[out[i].ExternalID]; ok {
			out[i] = p
		}
	}
	return out, nil
}

// personioFeed reads one XML feed. The decoder knows only the five entities of
// XML and never loads anything. A document type is refused, because a feed has
// none.
func (c *Client) personioFeed(ctx context.Context, target, slug string) ([]personioPosting, error) {
	data, err := c.get(ctx, target)
	if err != nil {
		return nil, err
	}
	incomplete := func(err error) error { return fmt.Errorf("%w: decode feed: %w", ErrIncomplete, err) }
	d := xml.NewDecoder(bytes.NewReader(data))
	var out []personioPosting
	depth, roots := 0, 0
	for {
		start := d.InputOffset()
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, incomplete(err)
		}
		switch t := token.(type) {
		case xml.Directive:
			return nil, fmt.Errorf("%w: feed has a document type", ErrIncomplete)
		case xml.EndElement:
			depth--
		case xml.StartElement:
			if depth == 0 {
				roots++
				if t.Name.Local != "workzag-jobs" || roots > 1 {
					return nil, fmt.Errorf("%w: not a job feed", ErrIncomplete)
				}
			}
			if depth != 1 || t.Name.Local != "position" {
				depth++
				continue
			}
			var j struct {
				ID    string   `xml:"id"`
				Title string   `xml:"name"`
				Texts []string `xml:"jobDescriptions>jobDescription>value"`
			}
			if err := d.DecodeElement(&j, &t); err != nil {
				return nil, incomplete(err)
			}
			if !personioID.MatchString(j.ID) {
				return nil, fmt.Errorf("%w: job without a numeric id", ErrIncomplete)
			}
			out = append(out, personioPosting{
				Posting: Posting{
					ExternalID: j.ID,
					Title:      j.Title,
					// Built here, so that the feed cannot choose where a link goes.
					URL:     "https://" + slug + ".jobs.personio.de/job/" + j.ID,
					Payload: bytes.Clone(data[start:d.InputOffset()]),
				},
				hasText: strings.TrimSpace(strings.Join(j.Texts, "")) != "",
			})
		}
	}
	if roots == 0 {
		return nil, fmt.Errorf("%w: not a job feed", ErrIncomplete)
	}
	return out, nil
}
