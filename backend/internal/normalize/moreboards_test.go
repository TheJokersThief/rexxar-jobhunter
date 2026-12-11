package normalize_test

import (
	"strings"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func rawLocations(n store.NormalizedJob) string {
	var out []string
	for _, l := range n.Locations {
		out = append(out, l.Raw)
	}
	return strings.Join(out, "; ")
}

func TestWorkable(t *testing.T) {
	n, err := normalize.Workable([]byte(`{"title":"Go Engineer","department":"Tech","employment_type":"Full-time",
		"telecommuting":true,"published_on":"2026-10-23","description":"<p>Write Go.</p>",
		"locations":[{"city":"Dublin","region":"Leinster","country":"Ireland","hidden":false},{"city":"X","hidden":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "Go Engineer" || n.Department != "Tech" || n.EmploymentType != "full_time" || n.Description != "Write Go." ||
		rawLocations(n) != "Dublin, Leinster, Ireland" || n.BoardCreatedAt == nil || len(n.Candidates) != 1 || n.Candidates[0].Value != "remote" {
		t.Errorf("job = %+v", n)
	}
}

const smartItem = `{"name":"Buyer","releasedDate":"2026-12-10T10:58:08.129Z","department":{"label":"Manufacturing"},
	"typeOfEmployment":{"label":"Full-time"},
	"location":{"city":"Bac Ninh","country":"vn","remote":false,"hybrid":true,"fullLocation":"Bac Ninh, , Vietnam"}}`

func TestSmartRecruiters(t *testing.T) {
	n, err := normalize.SmartRecruiters([]byte(smartItem),
		[]byte(`{"jobAd":{"sections":{"jobDescription":{"title":"Job Description","text":"<p>Plan.</p>"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "Buyer" || n.Department != "Manufacturing" || n.EmploymentType != "full_time" ||
		n.Description != "Job Description\nPlan." || rawLocations(n) != "Bac Ninh, Vietnam" || n.Locations[0].Country != "VN" ||
		n.BoardCreatedAt == nil || len(n.Candidates) != 1 || n.Candidates[0].Value != "hybrid" {
		t.Errorf("job = %+v", n)
	}
	// The list alone gives the title at once.
	if n, err = normalize.SmartRecruiters([]byte(smartItem), nil); err != nil || n.Title != "Buyer" || n.Description != "" {
		t.Errorf("without detail: %+v %v", n, err)
	}
}

func TestWorkday(t *testing.T) {
	item := []byte(`{"title":"PM","externalPath":"/job/x/PM_R1","locationsText":"2 Locations"}`)
	n, err := normalize.Workday(item, []byte(`{"jobDescription":"<p>Plan.</p>","location":"Remote, USA",
		"additionalLocations":["Cork, Ireland"],"startDate":"2026-11-30","timeType":"Full time","remoteType":"Remote"}`))
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "PM" || n.Description != "Plan." || rawLocations(n) != "Remote, USA; Cork, Ireland" ||
		n.EmploymentType != "full_time" || n.BoardCreatedAt == nil || len(n.Candidates) != 1 {
		t.Errorf("job = %+v", n)
	}
	// A count of locations is not a location.
	if n, err = normalize.Workday(item, nil); err != nil || len(n.Locations) != 0 {
		t.Errorf("without detail: %+v %v", n, err)
	}
}
