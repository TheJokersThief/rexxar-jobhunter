package normalize

import (
	"encoding/json"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Lever normalizes one board posting.
func Lever(snapshot []byte) (store.NormalizedJob, error) {
	var src struct {
		Title       string `json:"text"`
		Description string `json:"description"`
		Lists       []struct {
			Title   string `json:"text"`
			Content string `json:"content"`
		} `json:"lists"`
		Additional        string `json:"additional"`
		SalaryDescription string `json:"salaryDescription"`
		CreatedAt         int64  `json:"createdAt"`
		Country           string `json:"country"`
		WorkplaceType     string `json:"workplaceType"`
		Categories        struct {
			Commitment   string   `json:"commitment"`
			Department   string   `json:"department"`
			Team         string   `json:"team"`
			Location     string   `json:"location"`
			AllLocations []string `json:"allLocations"`
		} `json:"categories"`
		Salary *struct {
			Min      *float64 `json:"min"`
			Max      *float64 `json:"max"`
			Currency string   `json:"currency"`
			Interval string   `json:"interval"`
		} `json:"salaryRange"`
	}
	if err := json.Unmarshal(snapshot, &src); err != nil {
		return store.NormalizedJob{}, fmt.Errorf("lever snapshot: %w", err)
	}

	content := src.Description
	for _, l := range src.Lists {
		content += "<h3>" + html.EscapeString(l.Title) + "</h3><ul>" + l.Content + "</ul>"
	}
	content += "<div>" + src.Additional + "</div><div>" + src.SalaryDescription + "</div>"

	description, markup := htmlText(content)
	n := store.NormalizedJob{
		Title:          src.Title,
		Department:     src.Categories.Department,
		Team:           src.Categories.Team,
		Description:    description,
		Markup:         markup,
		EmploymentType: commitment(src.Categories.Commitment),
		Candidates:     workModeCandidate(src.WorkplaceType),
	}
	names := src.Categories.AllLocations
	if len(names) == 0 {
		names = []string{src.Categories.Location}
	}
	for _, name := range names {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		l := location(name)
		// The country belongs to the main location only.
		if l.Country == "" && name == strings.TrimSpace(src.Categories.Location) {
			l.Country = src.Country
		}
		n.Locations = append(n.Locations, l)
	}
	if src.CreatedAt > 0 {
		t := time.UnixMilli(src.CreatedAt).UTC()
		n.BoardCreatedAt = &t
	}
	if s := src.Salary; s != nil && strings.HasPrefix(s.Interval, "per-year") {
		n.SalaryMin, n.SalaryMax, n.SalaryCurrency = yearly(s.Min, s.Max, s.Currency)
	}
	return n, nil
}

// maxYearly is far above any real salary. It keeps the conversion to cents
// inside an int64.
const maxYearly = 1e12

// yearly returns a salary only when both bounds and the currency are clear.
func yearly(lo, hi *float64, currency string) (*int64, *int64, string) {
	if lo == nil || hi == nil || currency == "" || *lo < 1 || *hi < *lo || *hi > maxYearly {
		return nil, nil, ""
	}
	low, high := int64(*lo), int64(*hi)
	return &low, &high, currency
}

// commitment reads Lever's free text. A text that names no type, or more than
// one, is unknown.
func commitment(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) })
	joined := " " + strings.Join(words, " ") + " "
	has := func(phrases ...string) bool {
		return slices.ContainsFunc(phrases, func(p string) bool { return strings.Contains(joined, " "+p+" ") })
	}
	// An internship is often also "full time", so it counts first.
	if has("intern", "internship") {
		return "intern"
	}
	found := []string{}
	for _, t := range []struct {
		name    string
		matched bool
	}{
		{"full_time", has("full time", "fulltime")},
		{"part_time", has("part time", "parttime")},
		{"contract", has("contract", "contractor")},
		{"temporary", has("temporary", "fixed term")},
	} {
		if t.matched {
			found = append(found, t.name)
		}
	}
	if len(found) != 1 {
		return "unknown"
	}
	return found[0]
}
