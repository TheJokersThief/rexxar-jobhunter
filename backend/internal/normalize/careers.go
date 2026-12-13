package normalize

import (
	"cmp"
	"encoding/json"
	"fmt"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Careers normalizes one job page of a careers site. The snapshot comes from the
// sitemap. detail is the JobPosting data of the page, and may be nil.
func Careers(snapshot []byte, detail []byte) (store.NormalizedJob, error) {
	var src struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(snapshot, &src); err != nil {
		return store.NormalizedJob{}, fmt.Errorf("careers snapshot: %w", err)
	}
	var det struct {
		Title          string  `json:"title"`
		Description    string  `json:"description"`
		DatePosted     string  `json:"datePosted"`
		EmploymentType string  `json:"employmentType"`
		Department     string  `json:"department"`
		Remote         bool    `json:"remote"`
		Locations      []place `json:"locations"`
	}
	if detail != nil {
		if err := json.Unmarshal(detail, &det); err != nil {
			return store.NormalizedJob{}, fmt.Errorf("careers detail: %w", err)
		}
	}

	description, markup := htmlText(det.Description)
	n := store.NormalizedJob{
		Title:          cmp.Or(det.Title, src.Title),
		Department:     det.Department,
		Description:    description,
		Markup:         markup,
		EmploymentType: commitment(det.EmploymentType),
		BoardCreatedAt: careersDate(det.DatePosted),
	}
	if det.Remote {
		n.Candidates = workModeCandidate("remote")
	}
	for _, p := range det.Locations {
		if l, ok := p.location(); ok {
			n.Locations = append(n.Locations, l)
		}
	}
	return n, nil
}

// careersDate reads the date layouts that careers sites publish. The last one is
// the default text of a Java date.
func careersDate(s string) *time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", time.DateOnly, "Mon Jan 02 15:04:05 MST 2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}
