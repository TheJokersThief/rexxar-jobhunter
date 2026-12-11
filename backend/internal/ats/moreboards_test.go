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
	//go:embed testdata/workday.json
	workdayBoard string
	//go:embed testdata/workday_posting.json
	workdayPosting string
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
	c.WorkableURL, c.SmartRecruitersURL, c.WorkdayURL = c.BaseURL, c.BaseURL, c.BaseURL+"/{tenant}.{host}"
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

func TestWorkdayJobs(t *testing.T) {
	c, requests := recording(t, fixed(workdayBoard))
	got, err := c.Jobs(context.Background(), "workday", "acme/wd5/External_Careers")
	if err != nil || len(got) != 2 {
		t.Fatalf("%d postings, %v", len(got), err)
	}
	if got[0].ExternalID != "/job/San-Jose/Senior-Software-Engineer_R100001" ||
		got[0].URL != "https://acme.wd5.myworkdayjobs.com/External_Careers/job/San-Jose/Senior-Software-Engineer_R100001" {
		t.Errorf("posting = %q %q", got[0].ExternalID, got[0].URL)
	}
	// "Posted Today" changes each day, and must not make a new Snapshot.
	if s := string(got[0].Payload); strings.Contains(s, "Posted") {
		t.Errorf("payload = %s", s)
	}
	want := []string{`POST /acme.wd5/wday/cxs/acme/External_Careers/jobs {"appliedFacets":{},"limit":20,"offset":0,"searchText":""}`}
	if !slices.Equal(*requests, want) {
		t.Errorf("requests = %q", *requests)
	}
}

func wdPage(total, from, n int) string {
	items := []string{}
	for i := from; i < from+n; i++ {
		items = append(items, fmt.Sprintf(`{"title":"Job","externalPath":"/job/x/Job_%d"}`, i))
	}
	return fmt.Sprintf(`{"total":%d,"jobPostings":[%s]}`, total, strings.Join(items, ","))
}

func wdPages(t *testing.T, pages map[int]string) *ats.Client {
	c, _ := recording(t, func(_ *http.Request, body string) string {
		var q struct{ Offset int }
		_ = json.Unmarshal([]byte(body), &q)
		return pages[q.Offset]
	})
	return c
}

// Only the first page of a Workday list states the total.
func TestWorkdayPages(t *testing.T) {
	c := wdPages(t, map[int]string{0: wdPage(45, 0, 20), 20: wdPage(0, 20, 20), 40: wdPage(0, 40, 5)})
	got, err := c.Jobs(context.Background(), "workday", "acme/wd1/x")
	if err != nil || len(got) != 45 {
		t.Fatalf("%d postings, %v", len(got), err)
	}
}

func TestWorkdayRefusesPartialLists(t *testing.T) {
	for name, second := range map[string]string{
		"empty page":    wdPage(0, 0, 0),
		"short":         wdPage(0, 20, 2),
		"repeated jobs": wdPage(0, 0, 5),
		"total changed": wdPage(26, 20, 5),
		"error page":    `<html></html>`,
		"leaves site":   `{"total":0,"jobPostings":[{"externalPath":"/job/../../x"}]}`,
	} {
		c := wdPages(t, map[int]string{0: wdPage(25, 0, 20), 20: second})
		if _, err := c.Jobs(context.Background(), "workday", "acme/wd1/x"); !errors.Is(err, ats.ErrIncomplete) {
			t.Errorf("%s: err %v", name, err)
		}
	}
	c := wdPages(t, map[int]string{0: wdPage(2000, 0, 20)})
	if _, err := c.Jobs(context.Background(), "workday", "acme/wd1/x"); !errors.Is(err, ats.ErrTooLarge) {
		t.Errorf("capped board: err %v", err)
	}
}

func TestWorkdaySlugCannotChooseTheHost(t *testing.T) {
	c, requests := recording(t, fixed(workdayBoard))
	for _, slug := range []string{
		"", "acme", "acme/wd5", "acme/wd5/a/b", "evil.com/wd5/x", "a@b/wd5/x", "acme/evil.com/x", "acme/wd/x",
		"acme/wd05/x", "acme/wd5/..", "acme/wd5/a?b", "ACME/wd5/x", "acme/wd5/", "-a/wd5/x",
	} {
		if _, err := c.Jobs(context.Background(), "workday", slug); err == nil {
			t.Errorf("slug %q was fetched", slug)
		}
	}
	for _, path := range []string{"", "/x", "/job/..", "/job/a/%2e%2e/b", "/job/a%2Fb", "/job/a?b", "//evil.com/job/a"} {
		if _, err := c.Detail(context.Background(), "workday", "acme/wd5/x", path); err == nil {
			t.Errorf("path %q was fetched", path)
		}
	}
	if len(*requests) != 0 {
		t.Errorf("requests = %q", *requests)
	}
}

func TestWorkdayDetail(t *testing.T) {
	c, requests := recording(t, fixed(workdayPosting))
	got, err := c.Detail(context.Background(), "workday", "acme/wd5/x", "/job/Remote-USA/Product-Manager_R100002-1")
	if err != nil || !strings.Contains(string(got), "jobDescription") || strings.Contains(string(got), "hiringOrganization") {
		t.Fatalf("%s %v", got, err)
	}
	if want := []string{"GET /acme.wd5/wday/cxs/acme/x/job/Remote-USA/Product-Manager_R100002-1"}; !slices.Equal(*requests, want) {
		t.Errorf("requests = %q", *requests)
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

// A challenge or a limit must not be met with more requests, from this board or
// from another one of the same kind.
func TestWorkdayStopsAfterAChallenge(t *testing.T) {
	for name, answer := range map[string]func(http.ResponseWriter){
		"429": func(w http.ResponseWriter) { w.WriteHeader(http.StatusTooManyRequests) },
		"429 with a short wait": func(w http.ResponseWriter) {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
		},
		// https://developers.cloudflare.com/cloudflare-challenges/challenge-types/challenge-pages/detect-response/
		"403 challenge": func(w http.ResponseWriter) {
			w.Header().Set("Cf-Mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
		},
	} {
		requests := 0
		c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			requests++
			answer(w)
		})
		c.WorkdayURL = c.BaseURL
		_, listErr := c.Jobs(context.Background(), "workday", "acme/wd5/x")
		_, detailErr := c.Detail(context.Background(), "workday", "other/wd1/y", "/job/a/b")
		for _, err := range []error{listErr, detailErr} {
			var limited *ats.RateLimitedError
			if !errors.As(err, &limited) || limited.After < 5*time.Hour {
				t.Errorf("%s: err %v", name, err)
			}
		}
		if requests != 1 {
			t.Errorf("%s: %d requests", name, requests)
		}
	}
}
