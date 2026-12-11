package ats_test

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
)

var (
	//go:embed testdata/workable.json
	workableBoard string
	//go:embed testdata/workable_repeated.json
	workableRepeated string
	//go:embed testdata/smartrecruiters.json
	smartRecruitersBoard string
	//go:embed testdata/smartrecruiters_posting.json
	smartRecruitersPosting string
)

// recording serves answer and records each request with its body.
func recording(t *testing.T, answer func(r *http.Request, body string) string) (*ats.Client, *[]string) {
	t.Helper()
	requests := &[]string{}
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*requests = append(*requests, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(b)))
		_, _ = io.WriteString(w, answer(r, string(b)))
	})
	c.WorkableURL, c.SmartRecruitersURL = c.BaseURL, c.BaseURL
	return c, requests
}

func fixed(body string) func(*http.Request, string) string {
	return func(*http.Request, string) string { return body }
}

func TestWorkableMergesRepeatedShortcode(t *testing.T) {
	c, _ := recording(t, fixed(workableRepeated))
	got, err := c.Jobs(context.Background(), "workable", "awesomemotive")
	if err != nil || len(got) != 1 {
		t.Fatalf("%d postings, %v", len(got), err)
	}
	var job struct {
		Locations []struct {
			Country string `json:"country"`
		} `json:"locations"`
	}
	if err := json.Unmarshal(got[0].Payload, &job); err != nil {
		t.Fatal(err)
	}
	countries := []string{}
	for _, l := range job.Locations {
		countries = append(countries, l.Country)
	}
	if !slices.Equal(countries, []string{"United States", "India", "Brazil"}) {
		t.Errorf("locations %v", countries)
	}

	// Two jobs that share a shortcode must not become one.
	other := strings.Replace(workableRepeated, `"AI Engineer"`, `"Designer"`, 1)
	c, _ = recording(t, fixed(other))
	if _, err := c.Jobs(context.Background(), "workable", "awesomemotive"); !errors.Is(err, ats.ErrIncomplete) {
		t.Errorf("different jobs: %v", err)
	}
}

func TestWorkableJobs(t *testing.T) {
	c, requests := recording(t, fixed(workableBoard))
	got, err := c.Jobs(context.Background(), "workable", "mercari")
	if err != nil || len(got) != 2 {
		t.Fatalf("%d postings, %v", len(got), err)
	}
	if got[0].ExternalID != "34A6936C9F" || got[0].URL != "https://apply.workable.com/j/34A6936C9F" {
		t.Errorf("posting = %q %q", got[0].ExternalID, got[0].URL)
	}
	if want := []string{"GET /api/v1/widget/accounts/mercari?details=true"}; !slices.Equal(*requests, want) {
		t.Errorf("requests = %q", *requests)
	}
}

func TestSmartRecruitersJobsHaveNoPersonNames(t *testing.T) {
	c, _ := recording(t, fixed(smartRecruitersBoard))
	got, err := c.Jobs(context.Background(), "smartrecruiters", "aristanetworks")
	if err != nil || len(got) != 2 {
		t.Fatalf("%d postings, %v", len(got), err)
	}
	if got[0].ExternalID != "744000166420699" || got[0].Title != "Supply Chain Manager" ||
		got[0].URL != "https://jobs.smartrecruiters.com/aristanetworks/744000166420699" {
		t.Errorf("posting = %+v", got[0])
	}
	for _, p := range got {
		if s := string(p.Payload); strings.Contains(s, "creator") || strings.Contains(s, `"ref"`) {
			t.Errorf("payload = %s", s)
		}
	}
}

func srPage(total int, ids ...int) string {
	items := make([]string, len(ids))
	for i, id := range ids {
		items[i] = fmt.Sprintf(`{"id":"%d","name":"Job %d"}`, id, id)
	}
	return fmt.Sprintf(`{"totalFound":%d,"content":[%s]}`, total, strings.Join(items, ","))
}

func TestSmartRecruitersPages(t *testing.T) {
	c, requests := recording(t, func(r *http.Request, _ string) string {
		if r.URL.Query().Get("offset") == "0" {
			return srPage(3, 1, 2)
		}
		return srPage(3, 3)
	})
	got, err := c.Jobs(context.Background(), "smartrecruiters", "acme")
	if err != nil || len(got) != 3 {
		t.Fatalf("%d postings, %v", len(got), err)
	}
	want := []string{"GET /v1/companies/acme/postings?limit=100&offset=0", "GET /v1/companies/acme/postings?limit=100&offset=2"}
	if !slices.Equal(*requests, want) {
		t.Errorf("requests = %q", *requests)
	}
}

// A partial list would close the Jobs that it misses.
func TestSmartRecruitersRefusesPartialLists(t *testing.T) {
	for name, second := range map[string]string{
		"empty page":    srPage(3),
		"total changed": srPage(4, 3),
		"repeated job":  srPage(3, 2),
		"too many":      srPage(3, 3, 4),
		"not a list":    `{}`,
	} {
		c, _ := recording(t, func(r *http.Request, _ string) string {
			if r.URL.Query().Get("offset") == "0" {
				return srPage(3, 1, 2)
			}
			return second
		})
		if _, err := c.Jobs(context.Background(), "smartrecruiters", "acme"); !errors.Is(err, ats.ErrIncomplete) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestSmartRecruitersDetail(t *testing.T) {
	c, requests := recording(t, fixed(smartRecruitersPosting))
	got, err := c.Detail(context.Background(), "smartrecruiters", "acme", "744000166420699")
	if err != nil || strings.Contains(string(got), "creator") || !strings.Contains(string(got), "jobAd") {
		t.Fatalf("%s %v", got, err)
	}
	if want := []string{"GET /v1/companies/acme/postings/744000166420699"}; !slices.Equal(*requests, want) {
		t.Errorf("requests = %q", *requests)
	}
	if _, err := c.Detail(context.Background(), "smartrecruiters", "acme", "../x"); err == nil || len(*requests) != 1 {
		t.Errorf("a bad id was fetched: %v", *requests)
	}
}

func TestPaceSpacesRequests(t *testing.T) {
	c, _ := recording(t, fixed(`{"jobs":[]}`))
	c.Pace = map[string]time.Duration{"workable": 50 * time.Millisecond}
	start := time.Now()
	for range 3 {
		if _, err := c.Jobs(context.Background(), "workable", "a"); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 100*time.Millisecond {
		t.Errorf("3 requests took %s", d)
	}
}
