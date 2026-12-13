package ats_test

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
)

const (
	careersHost    = "careers.example.com"
	careersSlug    = careersHost + "/sitemap.xml"
	careersJobPath = "/us/en/job/R1/Data-Engineer"
	careersJobURL  = "https://" + careersHost + careersJobPath
)

// urlSet makes a sitemap of these addresses.
func urlSet(locs ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	for _, loc := range locs {
		fmt.Fprintf(&b, "<url><loc>%s</loc></url>", loc)
	}
	b.WriteString(`</urlset>`)
	return b.String()
}

// sitemapIndex makes an index of these child sitemaps.
func sitemapIndex(locs ...string) string {
	var b strings.Builder
	b.WriteString(`<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	for _, loc := range locs {
		fmt.Fprintf(&b, "<sitemap><loc>%s</loc></sitemap>", loc)
	}
	b.WriteString(`</sitemapindex>`)
	return b.String()
}

// careersPages serves these bodies by request URI and records the requests.
// Other addresses give 404.
func careersPages(t *testing.T, bodies map[string]string) (*ats.Client, *[]string) {
	t.Helper()
	requests := &[]string{}
	return careerSites(t, func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.URL.RequestURI())
		body, ok := bodies[r.URL.RequestURI()]
		if !ok || r.Host != careersHost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprint(w, body)
	}), requests
}

func TestCareersJobs(t *testing.T) {
	c, _ := careersPages(t, map[string]string{"/sitemap.xml": urlSet(careersJobURL)})
	got, err := c.Jobs(t.Context(), "careers", careersSlug)
	if err != nil || len(got) != 1 {
		t.Fatalf("%v, %v", got, err)
	}
	p := got[0]
	if p.ExternalID != careersJobPath || p.Title != "Data Engineer" || p.URL != careersJobURL ||
		string(p.Payload) != `{"url":"`+careersJobURL+`","title":"Data Engineer"}` {
		t.Errorf("posting = %+v %s", p, p.Payload)
	}
	if ats.Host("careers", careersSlug) != careersHost || !ats.NeedsDetail("careers") {
		t.Error("Host or NeedsDetail")
	}
}

func TestCareersIndex(t *testing.T) {
	c, _ := careersPages(t, map[string]string{
		"/sitemap.xml": sitemapIndex("https://"+careersHost+"/a.xml", "https://other.example.com/x.xml",
			"https://"+careersHost+"/b.xml"),
		"/a.xml": urlSet("https://" + careersHost + "/job/1/One"),
		"/b.xml": urlSet("https://" + careersHost + "/jobs/Two%20Words/2"),
	})
	got, err := c.Jobs(t.Context(), "careers", careersSlug)
	if err != nil || !slices.Equal(ids(got), []string{"/job/1/One", "/jobs/Two%20Words/2"}) || got[1].Title != "Two Words" {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestCareersIndexPrefersEnglish(t *testing.T) {
	c, requests := careersPages(t, map[string]string{
		"/sitemap.xml": sitemapIndex("https://"+careersHost+"/jobs-de.xml", "https://"+careersHost+"/jobs-en.xml",
			"https://"+careersHost+"/more_en.xml"),
		"/jobs-en.xml": urlSet("https://" + careersHost + "/job/1/One"),
		"/more_en.xml": urlSet("https://" + careersHost + "/job/2/Two"),
	})
	got, err := c.Jobs(t.Context(), "careers", careersSlug)
	if err != nil || len(got) != 2 || slices.Contains(*requests, "/jobs-de.xml") {
		t.Fatalf("%v, %v, %v", ids(got), err, *requests)
	}
}

func TestCareersFiltersURLs(t *testing.T) {
	base := "https://" + careersHost
	c, _ := careersPages(t, map[string]string{
		"/robots.txt": "User-agent: *\nDisallow: /job/secret\n",
		"/sitemap.xml": urlSet(
			"https://other.example.com/job/1/Other",
			"http://"+careersHost+"/job/2/Plain",
			base+"/category/sales-jobs/1",
			base+"/jobs",
			base+"/jobs/",
			base+"//job/3/Slashes",
			base+"/job/secret/4",
			base+"/job/5/Kept?lang=en&amp;a=1",
			base+"/job/5/Kept?lang=en&amp;a=1",
		),
	})
	got, err := c.Jobs(t.Context(), "careers", careersSlug)
	if err != nil || !slices.Equal(ids(got), []string{"/job/5/Kept?lang=en&a=1"}) {
		t.Fatalf("%v, %v", ids(got), err)
	}
}

func TestCareersRefusals(t *testing.T) {
	index := sitemapIndex("https://"+careersHost+"/a.xml", "https://"+careersHost+"/b.xml")
	for name, tt := range map[string]struct {
		bodies map[string]string
		status map[string]int
		header string
		want   error
		limit  time.Duration
	}{
		"403":       {status: map[string]int{"/sitemap.xml": 403}, want: ats.ErrBlocked},
		"challenge": {status: map[string]int{"/sitemap.xml": 403}, header: "challenge", limit: 6 * time.Hour},
		"429":       {status: map[string]int{"/sitemap.xml": 429}, limit: time.Minute},
		"404":       {want: ats.ErrNotFound},
		"410":       {status: map[string]int{"/sitemap.xml": 410}, want: ats.ErrNotFound},
		"robots disallow": {
			bodies: map[string]string{"/robots.txt": "User-agent: *\nDisallow: /sitemap.xml\n", "/sitemap.xml": urlSet()},
			want:   ats.ErrBlocked,
		},
		"robots 403":      {status: map[string]int{"/robots.txt": 403}, want: ats.ErrBlocked},
		"HTML sitemap":    {bodies: map[string]string{"/sitemap.xml": "<!DOCTYPE html><html></html>"}, want: ats.ErrIncomplete},
		"another XML":     {bodies: map[string]string{"/sitemap.xml": "<rss></rss>"}, want: ats.ErrIncomplete},
		"cut short":       {bodies: map[string]string{"/sitemap.xml": "<urlset><url>"}, want: ats.ErrIncomplete},
		"a document type": {bodies: map[string]string{"/sitemap.xml": "<!DOCTYPE urlset><urlset/>"}, want: ats.ErrIncomplete},
		"nested index": {
			bodies: map[string]string{"/sitemap.xml": index, "/a.xml": index, "/b.xml": urlSet()}, want: ats.ErrIncomplete,
		},
		"one child 404": {bodies: map[string]string{"/sitemap.xml": index, "/a.xml": urlSet()}, want: ats.ErrNotFound},
	} {
		c := careerSites(t, func(w http.ResponseWriter, r *http.Request) {
			if code := tt.status[r.URL.Path]; code != 0 {
				w.Header().Set("Cf-Mitigated", tt.header)
				w.WriteHeader(code)
				return
			}
			body, ok := tt.bodies[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = fmt.Fprint(w, body)
		})
		got, err := c.Jobs(t.Context(), "careers", careersSlug)
		var limited *ats.RateLimitedError
		switch {
		case tt.limit != 0:
			if !errors.As(err, &limited) || limited.After != tt.limit {
				t.Errorf("%s: %v", name, err)
			}
		case !errors.Is(err, tt.want):
			t.Errorf("%s: %v, %v", name, ids(got), err)
		}
	}
}

func TestCareersFailedRobotsOrChild(t *testing.T) {
	for _, failing := range []string{"/robots.txt", "/b.xml"} {
		c := careerSites(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case failing:
				w.WriteHeader(http.StatusInternalServerError)
			case "/sitemap.xml":
				_, _ = fmt.Fprint(w, sitemapIndex("https://"+careersHost+"/a.xml", "https://"+careersHost+"/b.xml"))
			case "/a.xml":
				_, _ = fmt.Fprint(w, urlSet(careersJobURL))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		})
		if got, err := c.Jobs(t.Context(), "careers", careersSlug); err == nil {
			t.Errorf("%s: %v", failing, ids(got))
		}
	}
}

func TestCareersSizeLimits(t *testing.T) {
	var many []string
	for i := range 10001 {
		many = append(many, fmt.Sprintf("https://%s/job/%d", careersHost, i))
	}
	c, _ := careersPages(t, map[string]string{"/sitemap.xml": urlSet(many...)})
	if _, err := c.Jobs(t.Context(), "careers", careersSlug); !errors.Is(err, ats.ErrTooLarge) {
		t.Errorf("postings: %v", err)
	}

	var children []string
	for i := range 51 {
		children = append(children, fmt.Sprintf("https://%s/%d.xml", careersHost, i))
	}
	c, _ = careersPages(t, map[string]string{"/sitemap.xml": sitemapIndex(children...)})
	if _, err := c.Jobs(t.Context(), "careers", careersSlug); !errors.Is(err, ats.ErrTooLarge) {
		t.Errorf("children: %v", err)
	}

	// Each file is under the limit, and both together are over it.
	c, _ = careersPages(t, map[string]string{
		"/sitemap.xml": sitemapIndex(children[:2]...),
		"/0.xml":       urlSet(careersJobURL),
		"/1.xml":       urlSet(careersJobURL),
	})
	c.MaxBytes = 400
	if _, err := c.Jobs(t.Context(), "careers", careersSlug); !errors.Is(err, ats.ErrTooLarge) {
		t.Errorf("bytes: %v", err)
	}
}

func TestCareersDetail(t *testing.T) {
	const page = `<script type="application/ld+json">{"@type":"JobPosting","title":"Data Engineer"}</script>`
	c, _ := careersPages(t, map[string]string{careersJobPath: page})
	got, err := c.Detail(t.Context(), "careers", careersSlug, careersJobPath)
	want, parseErr := ats.ParseJobPage([]byte(page))
	if err != nil || parseErr != nil || string(got) != string(want) {
		t.Fatalf("%s, %v, %v", got, err, parseErr)
	}
}

func TestCareersDetailStaysOnHost(t *testing.T) {
	c, requests := careersPages(t, nil)
	for _, id := range []string{"//evil.com/x", "https://evil.com/x", "@evil.com/x", ""} {
		if _, err := c.Detail(t.Context(), "careers", careersSlug, id); err == nil {
			t.Errorf("%q accepted", id)
		}
	}
	if len(*requests) != 0 {
		t.Errorf("requests %v", *requests)
	}
}

func TestCareersDetailDisallowed(t *testing.T) {
	c, requests := careersPages(t, map[string]string{"/robots.txt": "User-agent: *\nDisallow: /us/\n"})
	if _, err := c.Detail(t.Context(), "careers", careersSlug, careersJobPath); !errors.Is(err, ats.ErrBlocked) {
		t.Errorf("%v", err)
	}
	if !slices.Equal(*requests, []string{"/robots.txt"}) {
		t.Errorf("requests %v", *requests)
	}
}

func TestCareersCachesRobots(t *testing.T) {
	c, requests := careersPages(t, map[string]string{
		"/robots.txt":  "User-agent: *\nAllow: /\n",
		"/sitemap.xml": urlSet(careersJobURL),
	})
	for range 2 {
		if _, err := c.Jobs(t.Context(), "careers", careersSlug); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"/robots.txt", "/sitemap.xml", "/sitemap.xml"}; !slices.Equal(*requests, want) {
		t.Errorf("requests %v", *requests)
	}
}

func TestCareersWaitsForTheCrawlDelay(t *testing.T) {
	c, _ := careersPages(t, map[string]string{
		"/robots.txt":  "User-agent: *\nCrawl-delay: 0.2\n",
		"/sitemap.xml": urlSet(careersJobURL),
	})
	start := time.Now()
	for range 2 {
		if _, err := c.Jobs(t.Context(), "careers", careersSlug); err != nil {
			t.Fatal(err)
		}
	}
	// robots.txt, then two reads of the sitemap.
	if took := time.Since(start); took < 400*time.Millisecond {
		t.Errorf("took %s", took)
	}
}

func TestCareersRedirectOnSite(t *testing.T) {
	c := careerSites(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sitemap.xml":
			http.Redirect(w, r, "/moved.xml", http.StatusMovedPermanently)
		case "/moved.xml":
			_, _ = fmt.Fprint(w, urlSet(careersJobURL))
		case careersJobPath:
			http.Redirect(w, r, "/private/page", http.StatusFound)
		case "/robots.txt":
			_, _ = fmt.Fprint(w, "User-agent: *\nDisallow: /private/\n")
		default:
			t.Errorf("request %s", r.URL.Path)
		}
	})
	if got, err := c.Jobs(t.Context(), "careers", careersSlug); err != nil || len(got) != 1 {
		t.Errorf("%v, %v", got, err)
	}
	if _, err := c.Detail(t.Context(), "careers", careersSlug, careersJobPath); !errors.Is(err, ats.ErrBlocked) {
		t.Errorf("disallowed target: %v", err)
	}
}

func TestCareersRedirectOffSite(t *testing.T) {
	for to, blocked := range map[string]bool{
		"https://127.0.0.1/sitemap.xml":         true,
		"https://[::1]/sitemap.xml":             true,
		"https://other.example.com/sitemap.xml": true,
		"https://" + careersHost + ":8443/s":    true,
		"http://" + careersHost + "/s.xml":      false,
		"https://user@" + careersHost + "/s":    false,
	} {
		for _, from := range []string{"/robots.txt", "/sitemap.xml"} {
			requests := 0
			c := careerSites(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				if r.URL.Path == from {
					http.Redirect(w, r, to, http.StatusFound)
					return
				}
				w.WriteHeader(http.StatusNotFound)
			})
			_, err := c.Jobs(t.Context(), "careers", careersSlug)
			want := 1
			if from == "/sitemap.xml" {
				want = 2
			}
			if err == nil || errors.Is(err, ats.ErrBlocked) != blocked || requests != want {
				t.Errorf("%s to %s: %d requests, %v", from, to, requests, err)
			}
		}
	}
}

func TestCareersRefusalStopsRequests(t *testing.T) {
	for name, tt := range map[string]struct {
		status  int
		header  string
		waf     string
		blocked bool
		first   time.Duration
		held    time.Duration
	}{
		"403":       {status: 403, blocked: true, first: 12 * time.Hour, held: 6 * time.Hour},
		"challenge": {status: 403, header: "challenge", first: 6 * time.Hour, held: 6 * time.Hour},
		"429":       {status: 429, first: time.Minute, held: time.Minute},
		"aws waf":   {status: 202, waf: "challenge", first: 6 * time.Hour, held: 6 * time.Hour},
	} {
		requests := 0
		c := careerSites(t, func(w http.ResponseWriter, r *http.Request) {
			requests++
			if r.URL.Path == "/robots.txt" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Cf-Mitigated", tt.header)
			w.Header().Set("X-Amzn-Waf-Action", tt.waf)
			w.WriteHeader(tt.status)
		})
		check := func(err error, low, high time.Duration) {
			t.Helper()
			var limited *ats.RateLimitedError
			if !errors.As(err, &limited) || limited.After < low || limited.After > high ||
				errors.Is(err, ats.ErrBlocked) != tt.blocked {
				t.Errorf("%s: %v", name, err)
			}
		}
		_, err := c.Detail(t.Context(), "careers", careersSlug, careersJobPath)
		check(err, tt.first, tt.first)
		_, err = c.Detail(t.Context(), "careers", careersSlug, "/job/2/Other")
		check(err, tt.held-10*time.Second, tt.held)
		_, err = c.Jobs(t.Context(), "careers", careersSlug)
		check(err, tt.held-10*time.Second, tt.held)
		if requests != 2 {
			t.Errorf("%s: %d requests", name, requests)
		}
	}
}

func TestCareersTitleBeforeAnIDOnlyPath(t *testing.T) {
	want := map[string]string{
		"/senior-manager-x/job/JR-164279": "senior manager x",
		"/data-engineer/job/REQ-12345":    "data engineer",
		"/sales/job/R1/Data-Engineer":     "Data Engineer",
		"/us/en/job/JR-2":                 "JR 2",
	}
	var locs []string
	for path := range want {
		locs = append(locs, "https://"+careersHost+path)
	}
	c := careerSites(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sitemap.xml" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprint(w, urlSet(locs...))
	})
	got, err := c.Jobs(t.Context(), "careers", careersSlug)
	if err != nil || len(got) != len(want) {
		t.Fatalf("%d postings, %v", len(got), err)
	}
	for _, p := range got {
		if p.Title != want[p.ExternalID] {
			t.Errorf("%s: title %q, want %q", p.ExternalID, p.Title, want[p.ExternalID])
		}
	}
}
