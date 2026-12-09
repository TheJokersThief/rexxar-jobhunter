// Package normalize turns ATS Snapshots into normalized Job fields.
package normalize

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

type payRange struct {
	Min      *int64 `json:"min_cents"`
	Max      *int64 `json:"max_cents"`
	Currency string `json:"currency_type"`
}

// Greenhouse normalizes one board posting. detail is the per-job payload and may
// be nil.
func Greenhouse(snapshot, detail []byte) (store.NormalizedJob, error) {
	var src struct {
		Title       string `json:"title"`
		Content     string `json:"content"`
		UpdatedAt   string `json:"updated_at"`
		Departments []struct {
			Name string `json:"name"`
		} `json:"departments"`
		Location struct {
			Name string `json:"name"`
		} `json:"location"`
	}
	if err := json.Unmarshal(snapshot, &src); err != nil {
		return store.NormalizedJob{}, fmt.Errorf("greenhouse snapshot: %w", err)
	}
	var det struct {
		FirstPublished string     `json:"first_published"`
		Pay            []payRange `json:"pay_input_ranges"`
	}
	if detail != nil {
		if err := json.Unmarshal(detail, &det); err != nil {
			return store.NormalizedJob{}, fmt.Errorf("greenhouse detail: %w", err)
		}
	}

	n := store.NormalizedJob{
		Title:          src.Title,
		Description:    plainText(src.Content),
		Locations:      locations(src.Location.Name),
		EmploymentType: "unknown",
		BoardCreatedAt: boardTime(det.FirstPublished),
		BoardUpdatedAt: boardTime(src.UpdatedAt),
	}
	if len(src.Departments) > 0 {
		n.Department = src.Departments[0].Name
	}
	n.SalaryMin, n.SalaryMax, n.SalaryCurrency = salary(det.Pay)
	return n, nil
}

// A time the board sends in another format is treated as unknown, because it is
// not worth failing the whole Job.
func boardTime(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	t = t.UTC()
	return &t
}

// Amounts in different currencies cannot be compared, so only the ranges in the
// first currency count.
func salary(ranges []payRange) (lo, hi *int64, currency string) {
	for _, r := range ranges {
		if r.Currency != ranges[0].Currency {
			continue
		}
		if r.Min != nil && (lo == nil || *r.Min < *lo) {
			lo = r.Min
		}
		if r.Max != nil && (hi == nil || *r.Max > *hi) {
			hi = r.Max
		}
	}
	if lo == nil || hi == nil {
		return nil, nil, ""
	}
	low, high := *lo/100, *hi/100
	return &low, &high, ranges[0].Currency
}

func locations(name string) []store.Location {
	var out []store.Location
	for _, raw := range strings.FieldsFunc(name, func(r rune) bool { return r == ';' || r == '|' }) {
		if raw = strings.TrimSpace(raw); raw != "" {
			out = append(out, location(raw))
		}
	}
	return out
}

func location(raw string) store.Location {
	l := store.Location{Raw: raw}
	parts := strings.Split(raw, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	switch len(parts) {
	case 3:
		l.City, l.Region, l.Country = parts[0], parts[1], parts[2]
	case 2:
		l.City, l.Region = parts[0], parts[1]
	}
	return l
}

var (
	// Script and style bodies are not text, and may contain "<". As in a
	// browser, one that is not closed runs to the end.
	hidden = regexp.MustCompile(`(?is)<!--.*?(?:-->|$)|<script\b.*?(?:</script\s*>|$)|<style\b.*?(?:</style\s*>|$)`)
	// A quoted attribute value may contain ">". A quote that does not follow "="
	// opens no value.
	tag      = regexp.MustCompile(`<[a-zA-Z/!](?:=\s*"[^"]*"|=\s*'[^']*'|[^>])*>`)
	blockTag = regexp.MustCompile(`(?i)^</?(?:address|article|aside|blockquote|br|dd|div|dl|dt|figure|footer|h[1-6]|header|hr|li|main|nav|ol|p|pre|section|table|tbody|td|th|thead|tr|ul)\b`)
)

// plainText turns the entity-escaped HTML that Greenhouse sends into text with
// one line for each block.
func plainText(content string) string {
	return htmlText(html.UnescapeString(content))
}

// htmlText turns HTML into text with one line for each block.
func htmlText(content string) string {
	s := hidden.ReplaceAllString(content, "")
	s = tag.ReplaceAllStringFunc(s, func(t string) string {
		if blockTag.MatchString(t) {
			return "\n"
		}
		return ""
	})
	// Entities in the text itself were escaped twice. Unescaping them only now
	// keeps a literal "<" from being read as a tag.
	var lines []string
	for line := range strings.SplitSeq(html.UnescapeString(s), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
