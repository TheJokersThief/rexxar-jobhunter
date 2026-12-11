package ats

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	teamtailorPage = 100
	// The namespace of the location elements. It shows that a feed is from
	// Teamtailor.
	teamtailorSpace = "https://teamtailor.com/locations"
)

// The address of a job page, with the language that a site can put first.
var teamtailorPath = regexp.MustCompile(`^(?:/[a-z]{2}(?:-[A-Z]{2})?)?/jobs/[0-9]+(?:-[A-Za-z0-9_%-]*)?$`)

// teamtailorJobs reads every page of the public RSS feed of a career site. The
// feed states no total, so each page after the first starts at the last item
// of the page before. A change of the board during the read moves that item,
// which fails the read. The end is a page with only that item.
func (c *Client) teamtailorJobs(ctx context.Context, host string) ([]Posting, error) {
	if !CareerSite(host) {
		return nil, fmt.Errorf("ats: %q is not a career site", host)
	}
	var out []Posting
	var size int64
	seen := map[string]bool{}
	for {
		offset := max(0, len(out)-1)
		if err := c.pace(ctx, "teamtailor"); err != nil {
			return nil, err
		}
		data, err := c.careerSiteGet(ctx, "https://"+host+"/jobs.rss?per_page="+strconv.Itoa(teamtailorPage)+
			"&offset="+strconv.Itoa(offset))
		if err != nil {
			return nil, err
		}
		if size += int64(len(data)); size > c.maxBytes() {
			return nil, ErrTooLarge
		}
		page, err := teamtailorFeed(data, host)
		if err != nil {
			return nil, err
		}
		if len(out) > 0 {
			if len(page) == 0 || page[0].ExternalID != out[len(out)-1].ExternalID {
				return nil, fmt.Errorf("%w: the board changed during the read", ErrIncomplete)
			}
			page = page[1:]
		}
		if len(page) == 0 {
			return out, nil
		}
		for _, p := range page {
			if seen[p.ExternalID] {
				return nil, fmt.Errorf("%w: job without its own id", ErrIncomplete)
			}
			seen[p.ExternalID] = true
		}
		if out = append(out, page...); len(out) > maxPostings {
			return nil, ErrTooLarge
		}
	}
}

// teamtailorFeed reads one page. The decoder knows only the five entities of
// XML and never loads anything. A document type is refused, because a feed has
// none.
func teamtailorFeed(data []byte, host string) ([]Posting, error) {
	incomplete := func(err error) error { return fmt.Errorf("%w: decode feed: %w", ErrIncomplete, err) }
	d := xml.NewDecoder(bytes.NewReader(data))
	var out []Posting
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
				teamtailor := false
				for _, a := range t.Attr {
					teamtailor = teamtailor || a.Value == teamtailorSpace
				}
				if t.Name.Local != "rss" || !teamtailor || roots > 1 {
					return nil, fmt.Errorf("%w: not a Teamtailor feed", ErrIncomplete)
				}
			}
			// The items are in rss > channel.
			if depth != 2 || t.Name.Local != "item" {
				depth++
				continue
			}
			var j struct {
				ID    string `xml:"guid"`
				Title string `xml:"title"`
				Link  string `xml:"link"`
			}
			if err := d.DecodeElement(&j, &t); err != nil {
				return nil, incomplete(err)
			}
			link, err := url.Parse(strings.TrimSpace(j.Link))
			if err != nil || strings.TrimSpace(j.ID) == "" || !teamtailorPath.MatchString(link.EscapedPath()) {
				return nil, fmt.Errorf("%w: job without an id or a job page", ErrIncomplete)
			}
			out = append(out, Posting{
				ExternalID: strings.TrimSpace(j.ID),
				Title:      j.Title,
				// Built here, so that the feed cannot choose where a link goes.
				URL:     "https://" + host + link.EscapedPath(),
				Payload: bytes.Clone(bytes.TrimSpace(data[start:d.InputOffset()])),
			})
		}
	}
	if roots == 0 {
		return nil, fmt.Errorf("%w: not a Teamtailor feed", ErrIncomplete)
	}
	return out, nil
}
