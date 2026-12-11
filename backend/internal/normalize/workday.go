package normalize

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// The list gives only a count for a Job with more than one location.
var locationCount = regexp.MustCompile(`^[0-9]+ Locations$`)

// Workday normalizes one posting of the list. detail is the jobPostingInfo of
// the posting, which has the description, and may be nil. Neither states a
// salary in fields.
func Workday(snapshot, detail []byte) (store.NormalizedJob, error) {
	var src struct {
		Title         string `json:"title"`
		LocationsText string `json:"locationsText"`
	}
	if err := json.Unmarshal(snapshot, &src); err != nil {
		return store.NormalizedJob{}, fmt.Errorf("workday snapshot: %w", err)
	}
	var det struct {
		Description string   `json:"jobDescription"`
		Location    string   `json:"location"`
		Others      []string `json:"additionalLocations"`
		StartDate   string   `json:"startDate"`
		TimeType    string   `json:"timeType"`
		RemoteType  string   `json:"remoteType"`
	}
	if detail != nil {
		if err := json.Unmarshal(detail, &det); err != nil {
			return store.NormalizedJob{}, fmt.Errorf("workday detail: %w", err)
		}
	}
	description, markup := htmlText(det.Description)
	n := store.NormalizedJob{
		Title:          src.Title,
		Description:    description,
		Markup:         markup,
		EmploymentType: commitment(det.TimeType),
		BoardCreatedAt: boardDay(det.StartDate),
		Candidates:     workModeCandidate(det.RemoteType),
	}
	names := append([]string{det.Location}, det.Others...)
	if det.Location == "" && !locationCount.MatchString(src.LocationsText) {
		names = []string{src.LocationsText}
	}
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			n.Locations = append(n.Locations, location(name))
		}
	}
	return n, nil
}
