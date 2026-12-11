package normalize

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Workable normalizes one job of the careers page widget. It states no salary,
// and says only whether a Job is remote.
func Workable(snapshot []byte) (store.NormalizedJob, error) {
	var src struct {
		Title          string  `json:"title"`
		Department     string  `json:"department"`
		Description    string  `json:"description"`
		EmploymentType string  `json:"employment_type"`
		Experience     string  `json:"experience"`
		Telecommuting  bool    `json:"telecommuting"`
		PublishedOn    string  `json:"published_on"`
		City           string  `json:"city"`
		State          string  `json:"state"`
		Country        string  `json:"country"`
		Locations      []place `json:"locations"`
	}
	if err := json.Unmarshal(snapshot, &src); err != nil {
		return store.NormalizedJob{}, fmt.Errorf("workable snapshot: %w", err)
	}
	description, markup := htmlText(src.Description)
	n := store.NormalizedJob{
		Title:          src.Title,
		Department:     src.Department,
		Description:    description,
		Markup:         markup,
		EmploymentType: commitment(src.EmploymentType),
		BoardCreatedAt: boardDay(src.PublishedOn),
	}
	if src.Experience == "Internship" {
		n.EmploymentType = "intern"
	}
	if src.Telecommuting {
		n.Candidates = workModeCandidate("remote")
	}
	if len(src.Locations) == 0 {
		src.Locations = []place{{City: src.City, Region: src.State, Country: src.Country}}
	}
	for _, p := range src.Locations {
		if l, ok := p.location(); ok && !p.Hidden {
			n.Locations = append(n.Locations, l)
		}
	}
	return n, nil
}

// place is a location that a board gives in parts.
type place struct {
	City    string `json:"city"`
	Region  string `json:"region"`
	Country string `json:"country"`
	Hidden  bool   `json:"hidden"`
}

// location joins the parts. It says false when there are none.
func (p place) location() (store.Location, bool) {
	var parts []string
	for _, s := range []string{p.City, p.Region, p.Country} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	return store.Location{
		Raw: strings.Join(parts, ", "), City: p.City, Region: p.Region, Country: p.Country,
	}, len(parts) > 0
}

// boardDay reads a date without a time.
func boardDay(s string) *time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil
	}
	return &t
}
