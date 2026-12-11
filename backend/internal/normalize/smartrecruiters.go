package normalize

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

type smartSection struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// SmartRecruiters normalizes one posting of the list. detail is the posting
// itself, which has the description, and may be nil.
func SmartRecruiters(snapshot, detail []byte) (store.NormalizedJob, error) {
	var src struct {
		Title      string `json:"name"`
		ReleasedAt string `json:"releasedDate"`
		Department struct {
			Label string `json:"label"`
		} `json:"department"`
		Employment struct {
			Label string `json:"label"`
		} `json:"typeOfEmployment"`
		Experience struct {
			ID string `json:"id"`
		} `json:"experienceLevel"`
		Location struct {
			place
			Full   string `json:"fullLocation"`
			Remote bool   `json:"remote"`
			Hybrid bool   `json:"hybrid"`
		} `json:"location"`
	}
	if err := json.Unmarshal(snapshot, &src); err != nil {
		return store.NormalizedJob{}, fmt.Errorf("smartrecruiters snapshot: %w", err)
	}
	var det struct {
		JobAd struct {
			Sections struct {
				Company        smartSection `json:"companyDescription"`
				Job            smartSection `json:"jobDescription"`
				Qualifications smartSection `json:"qualifications"`
				Additional     smartSection `json:"additionalInformation"`
			} `json:"sections"`
		} `json:"jobAd"`
	}
	if detail != nil {
		if err := json.Unmarshal(detail, &det); err != nil {
			return store.NormalizedJob{}, fmt.Errorf("smartrecruiters detail: %w", err)
		}
	}

	var content strings.Builder
	s := det.JobAd.Sections
	for _, section := range []smartSection{s.Company, s.Job, s.Qualifications, s.Additional} {
		if section.Text != "" {
			content.WriteString("<h3>" + html.EscapeString(section.Title) + "</h3><div>" + section.Text + "</div>")
		}
	}
	description, markup := htmlText(content.String())
	n := store.NormalizedJob{
		Title:          src.Title,
		Department:     src.Department.Label,
		Description:    description,
		Markup:         markup,
		EmploymentType: commitment(src.Employment.Label),
		BoardCreatedAt: boardTime(src.ReleasedAt),
	}
	if src.Experience.ID == "internship" {
		n.EmploymentType = "intern"
	}
	switch {
	case src.Location.Hybrid:
		n.Candidates = workModeCandidate("hybrid")
	case src.Location.Remote:
		n.Candidates = workModeCandidate("remote")
	}
	// The country is a code in lower case, and the full text has its name.
	src.Location.Country = strings.ToUpper(src.Location.Country)
	if l, ok := src.Location.location(); ok {
		// A part that is not there leaves an empty place between two commas.
		if full := strings.ReplaceAll(src.Location.Full, ", ,", ","); full != "" {
			l.Raw = full
		}
		n.Locations = []store.Location{l}
	}
	return n, nil
}
