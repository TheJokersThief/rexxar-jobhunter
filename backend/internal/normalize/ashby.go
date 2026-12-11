package normalize

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

type ashbyPlace struct {
	Location string `json:"location"`
	Address  struct {
		Postal struct {
			City    string `json:"addressLocality"`
			Region  string `json:"addressRegion"`
			Country string `json:"addressCountry"`
		} `json:"postalAddress"`
	} `json:"address"`
}

var ashbyTypes = map[string]string{
	"FullTime":  "full_time",
	"PartTime":  "part_time",
	"Intern":    "intern",
	"Contract":  "contract",
	"Temporary": "temporary",
}

// Ashby normalizes one board posting.
func Ashby(snapshot []byte) (store.NormalizedJob, error) {
	var src struct {
		ashbyPlace
		Title          string       `json:"title"`
		Department     string       `json:"department"`
		Team           string       `json:"team"`
		EmploymentType string       `json:"employmentType"`
		WorkplaceType  string       `json:"workplaceType"`
		IsRemote       bool         `json:"isRemote"`
		Description    string       `json:"descriptionHtml"`
		PublishedAt    string       `json:"publishedAt"`
		Secondary      []ashbyPlace `json:"secondaryLocations"`
		Compensation   struct {
			Summary []struct {
				Type     string   `json:"compensationType"`
				Interval string   `json:"interval"`
				Currency string   `json:"currencyCode"`
				Min      *float64 `json:"minValue"`
				Max      *float64 `json:"maxValue"`
			} `json:"summaryComponents"`
		} `json:"compensation"`
	}
	if err := json.Unmarshal(snapshot, &src); err != nil {
		return store.NormalizedJob{}, fmt.Errorf("ashby snapshot: %w", err)
	}

	// A Job that is not remote can still be hybrid, so only true states a mode.
	if src.WorkplaceType == "" && src.IsRemote {
		src.WorkplaceType = "remote"
	}
	description, markup := htmlText(src.Description)
	n := store.NormalizedJob{
		Title:          src.Title,
		Department:     src.Department,
		Team:           src.Team,
		Description:    description,
		Markup:         markup,
		EmploymentType: "unknown",
		BoardCreatedAt: boardTime(src.PublishedAt),
		Candidates:     workModeCandidate(src.WorkplaceType),
	}
	if t, ok := ashbyTypes[src.EmploymentType]; ok {
		n.EmploymentType = t
	}
	for _, p := range append([]ashbyPlace{src.ashbyPlace}, src.Secondary...) {
		if raw := strings.TrimSpace(p.Location); raw != "" {
			a := p.Address.Postal
			n.Locations = append(n.Locations, store.Location{Raw: raw, City: a.City, Region: a.Region, Country: a.Country})
		}
	}
	var ranges []payRange
	for _, c := range src.Compensation.Summary {
		if c.Type != "Salary" || c.Interval != "1 YEAR" {
			continue
		}
		if lo, hi, currency := yearly(c.Min, c.Max, c.Currency); lo != nil {
			low, high := *lo*100, *hi*100
			ranges = append(ranges, payRange{Min: &low, Max: &high, Currency: currency})
		}
	}
	n.SalaryMin, n.SalaryMax, n.SalaryCurrency = salary(ranges)
	return n, nil
}
