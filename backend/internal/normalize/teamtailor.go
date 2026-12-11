package normalize

import (
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Teamtailor normalizes one item of the RSS feed of a career site. The feed
// states no salary and no employment type.
func Teamtailor(snapshot []byte) (store.NormalizedJob, error) {
	var src struct {
		Title        string `xml:"title"`
		Description  string `xml:"description"`
		PubDate      string `xml:"pubDate"`
		RemoteStatus string `xml:"remoteStatus"`
		Department   string `xml:"department"`
		Locations    []struct {
			Name    string `xml:"name"`
			City    string `xml:"city"`
			Country string `xml:"country"`
		} `xml:"locations>location"`
	}
	if err := xml.Unmarshal(snapshot, &src); err != nil {
		return store.NormalizedJob{}, fmt.Errorf("teamtailor snapshot: %w", err)
	}
	description, markup := htmlText(src.Description)
	n := store.NormalizedJob{
		Title:          src.Title,
		Department:     src.Department,
		Description:    description,
		Markup:         markup,
		EmploymentType: "unknown",
	}
	if t, err := time.Parse(time.RFC1123Z, src.PubDate); err == nil {
		t = t.UTC()
		n.BoardCreatedAt = &t
	}
	// "none" is also the value of a Job on which nobody set it, so it states
	// nothing.
	switch src.RemoteStatus {
	case "fully":
		n.Candidates = workModeCandidate("remote")
	case "hybrid":
		n.Candidates = workModeCandidate("hybrid")
	}
	for _, p := range src.Locations {
		if l, ok := (place{City: p.City, Country: p.Country}).location(); ok {
			n.Locations = append(n.Locations, l)
		} else if name := strings.TrimSpace(p.Name); name != "" {
			n.Locations = append(n.Locations, location(name))
		}
	}
	return n, nil
}
