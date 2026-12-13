package normalize_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const careersSnapshot = `{"url":"u","title":"A B"}`

func TestCareers(t *testing.T) {
	got, err := normalize.Careers([]byte(careersSnapshot), []byte(`{"title":"A","description":"<p>x</p>",`+
		`"datePosted":"2026-01-02","employmentType":"","department":"Eng",`+
		`"locations":[{"city":"Austin","region":"TX","country":"US"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "A" || got.Description != "x" || got.Department != "Eng" || got.EmploymentType != "unknown" {
		t.Errorf("got %+v", got)
	}
	want := []store.Location{{Raw: "Austin, TX, US", City: "Austin", Region: "TX", Country: "US"}}
	if !reflect.DeepEqual(got.Locations, want) {
		t.Errorf("locations = %+v", got.Locations)
	}
	if got.BoardCreatedAt == nil || !got.BoardCreatedAt.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("created = %v", got.BoardCreatedAt)
	}
	if len(got.Candidates) != 0 {
		t.Errorf("candidates = %+v", got.Candidates)
	}

	full, err := normalize.Careers([]byte(careersSnapshot), []byte(`{"employmentType":"FULL_TIME"}`))
	if err != nil || full.EmploymentType != "full_time" || full.Title != "A B" {
		t.Errorf("got %+v, %v", full, err)
	}

	bare, err := normalize.Careers([]byte(careersSnapshot), nil)
	if err != nil || bare.Title != "A B" || bare.Description != "" || bare.EmploymentType != "unknown" {
		t.Errorf("without detail: %+v, %v", bare, err)
	}
}

func TestCareersDates(t *testing.T) {
	at := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for posted, want := range map[string]*time.Time{
		"2026-01-02T16:04:05+01:00":    &at,
		"2026-01-02T15:04:05":          &at,
		"2026-01-02":                   &day,
		"Fri Jan 02 15:04:05 UTC 2026": &at,
		"last week":                    nil,
		"":                             nil,
	} {
		got, err := normalize.Careers([]byte(careersSnapshot), fmt.Appendf(nil, `{"datePosted":%q}`, posted))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.BoardCreatedAt, want) {
			t.Errorf("%q: created = %v, want %v", posted, got.BoardCreatedAt, want)
		}
	}
}

func TestCareersRemote(t *testing.T) {
	got, err := normalize.Careers([]byte(careersSnapshot), []byte(`{"remote":true}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []store.Candidate{{Dimension: "work_mode", Source: "ats", Value: "remote"}}
	if !reflect.DeepEqual(got.Candidates, want) {
		t.Errorf("candidates = %+v", got.Candidates)
	}
}

func TestCareersWaitsForDetail(t *testing.T) {
	e := newEnv(t)
	c, err := e.s.CreateCompany(t.Context(), store.NewCompany{
		Name: "Careers Co", ATSKind: store.Careers, Slug: "careers.example.com/sitemap.xml",
	})
	if err != nil {
		t.Fatal(err)
	}
	e.cid = c.ID
	res := e.upsert(careersSnapshot)
	e.handle(res.SnapshotID)
	version, _, err := e.s.NormalizedState(t.Context(), res.JobID)
	if err != nil || version != 0 {
		t.Fatalf("saved before the detail: version %d, %v", version, err)
	}

	if err := e.s.SaveJobDetail(t.Context(), res.JobID, "u1", []byte(`{"title":"A","description":"<p>x</p>"}`), e.now); err != nil {
		t.Fatal(err)
	}
	e.handle(res.SnapshotID)
	if got := e.get(res.JobID); got.Title != "A" || got.Description != "x" {
		t.Errorf("got %+v", got)
	}
}

func TestCareersChanges(t *testing.T) {
	got := normalize.Changes(store.Careers, []byte(careersSnapshot), []byte(`{"url":"u","title":"C"}`))
	if !reflect.DeepEqual(got, []string{"title"}) {
		t.Errorf("changes = %v", got)
	}
}
