package normalize

import (
	"encoding/xml"
	"fmt"
	"html"
	"strconv"
	"strings"
	"unicode"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Personio normalizes one position of the XML job feed. The feed does not state
// a Work Mode, so only the keywords can give one.
func Personio(snapshot []byte) (store.NormalizedJob, error) {
	var src struct {
		Title      string   `xml:"name"`
		Department string   `xml:"department"`
		Office     string   `xml:"office"`
		Others     []string `xml:"additionalOffices>office"`
		Sections   []struct {
			Name  string `xml:"name"`
			Value string `xml:"value"`
		} `xml:"jobDescriptions>jobDescription"`
		EmploymentType string `xml:"employmentType"`
		Schedule       string `xml:"schedule"`
		CreatedAt      string `xml:"createdAt"`
		Salary         struct {
			Min      string `xml:"min"`
			Max      string `xml:"max"`
			Currency string `xml:"currencyCode"`
			Type     string `xml:"type"`
		} `xml:"salaryInformation"`
	}
	if err := xml.Unmarshal(snapshot, &src); err != nil {
		return store.NormalizedJob{}, fmt.Errorf("personio snapshot: %w", err)
	}

	var content strings.Builder
	for _, s := range src.Sections {
		content.WriteString("<h3>" + html.EscapeString(strings.TrimSpace(s.Name)) + "</h3><div>" + s.Value + "</div>")
	}
	description, markup := htmlText(content.String())
	n := store.NormalizedJob{
		Title:          src.Title,
		Department:     src.Department,
		Description:    description,
		Markup:         markup,
		EmploymentType: personioType(src.EmploymentType, src.Schedule),
		BoardCreatedAt: boardTime(src.CreatedAt),
	}
	for _, name := range append([]string{src.Office}, src.Others...) {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		l := store.Location{Raw: name}
		// An office can be a whole street address, which has no clear parts.
		if !strings.ContainsFunc(name, unicode.IsDigit) {
			l = location(name)
		}
		n.Locations = append(n.Locations, l)
	}
	if s := src.Salary; s.Type == "yearly" {
		n.SalaryMin, n.SalaryMax, n.SalaryCurrency = yearly(amount(s.Min), amount(s.Max), s.Currency)
	}
	return n, nil
}

// amount reads a number such as "33000.00". It returns nil for other text.
func amount(s string) *float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	// NaN is the only value that differs from itself, and passes each bound.
	if err != nil || v != v {
		return nil
	}
	return &v
}

// personioType reads the kind of contract first. Only for a permanent Job does
// the schedule say what the type is.
func personioType(kind, schedule string) string {
	switch kind {
	case "intern", "trainee":
		return "intern"
	case "freelance":
		return "contract"
	case "fixed_term", "temporary":
		return "temporary"
	}
	switch schedule {
	case "full-time":
		return "full_time"
	case "part-time":
		return "part_time"
	}
	return "unknown"
}
