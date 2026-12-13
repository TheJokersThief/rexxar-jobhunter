package ats_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
)

type jobPage struct {
	Title          string `json:"title"`
	Description    string `json:"description"`
	DatePosted     string `json:"datePosted"`
	EmploymentType string `json:"employmentType"`
	Department     string `json:"department"`
	Remote         bool   `json:"remote"`
	Locations      []struct {
		City    string `json:"city"`
		Region  string `json:"region"`
		Country string `json:"country"`
	} `json:"locations"`
}

func ldPage(docs ...string) string {
	var b strings.Builder
	b.WriteString("<html><head>")
	for _, d := range docs {
		b.WriteString(`<script type="application/ld+json">` + d + `</script>`)
	}
	b.WriteString("</head><body></body></html>")
	return b.String()
}

func parsePage(t *testing.T, page string) jobPage {
	t.Helper()
	data, err := ats.ParseJobPage([]byte(page))
	if err != nil {
		t.Fatalf("%v: %s", err, page)
	}
	var got jobPage
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestJobPageJSONLD(t *testing.T) {
	page := `<script type="application/ld+json">{"@type":"JobPosting","title":"A","description":"<p>x</p>","datePosted":"2026-01-02","jobLocation":{"@type":"Place","address":{"addressLocality":"Austin","addressRegion":"TX","addressCountry":"US"}}}</script>`
	want := `{"title":"A","description":"<p>x</p>","datePosted":"2026-01-02","employmentType":"","department":"","remote":false,"locations":[{"city":"Austin","region":"TX","country":"US"}]}`
	got, err := ats.ParseJobPage([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestJobPageShapes(t *testing.T) {
	for _, doc := range []string{
		`[{"@type":"WebSite"},{"@type":"JobPosting","title":"A"}]`,
		`{"@graph":[{"@type":"Organization"},{"@type":["JobPosting"],"title":"A"}]}`,
		"{\"@type\":\"JobPosting\",\"title\":\"A\",\"description\":\"a\nb\tc\"}",
	} {
		if got := parsePage(t, ldPage(doc)); got.Title != "A" || got.Locations == nil {
			t.Errorf("%s: got %+v", doc, got)
		}
	}
	got := parsePage(t, ldPage(`{"@type":"JobPosting","title":"A",
		"jobLocation":[{"address":{"addressLocality":"Pune","addressCountry":{"@type":"Country","name":"IN"}}},{"address":{"addressLocality":"Cork"}}],
		"employmentType":["FULL_TIME","INTERN"],"jobLocationType":"TELECOMMUTE","occupationalCategory":"Engineering"}`))
	if len(got.Locations) != 2 || got.Locations[0].Country != "IN" || got.Locations[1].City != "Cork" {
		t.Errorf("locations: %+v", got.Locations)
	}
	if got.EmploymentType != "FULL_TIME INTERN" || !got.Remote || got.Department != "Engineering" {
		t.Errorf("got %+v", got)
	}
}

func TestJobPageMicrodata(t *testing.T) {
	got := parsePage(t, `<div itemscope itemtype="http://schema.org/JobPosting">
		<h1 itemprop="title"> Staff <b>Engineer</b> </h1>
		<meta itemprop="datePosted" content="2026-01-02">
		<div itemprop="description"><p>x &amp; y</p></div>
		<span itemprop="hiringOrganization" itemscope itemtype="http://schema.org/Organization"><span itemprop="title">Acme</span></span>
		<span itemprop="jobLocation" itemscope itemtype="http://schema.org/Place">
			<span itemprop="address" itemscope itemtype="http://schema.org/PostalAddress">
				<span itemprop="addressLocality">Austin</span>
				<span itemprop="addressRegion">TX</span>
				<meta itemprop="addressCountry" content="US">
			</span>
		</span>
	</div>`)
	if got.Title != "Staff Engineer" || got.DatePosted != "2026-01-02" || got.Description != "<p>x &amp; y</p>" {
		t.Errorf("got %+v", got)
	}
	if len(got.Locations) != 1 || got.Locations[0].City != "Austin" || got.Locations[0].Region != "TX" || got.Locations[0].Country != "US" {
		t.Errorf("locations: %+v", got.Locations)
	}

	both := `<div itemscope itemtype="https://schema.org/JobPosting"><h1 itemprop="title">micro</h1></div>` +
		ldPage(`{"@type":"JobPosting","title":"ld"}`)
	if got := parsePage(t, both); got.Title != "ld" {
		t.Errorf("JSON-LD must win, got %q", got.Title)
	}
}

func TestJobPageEntities(t *testing.T) {
	got := parsePage(t, ldPage(`{"@type":"JobPosting","title":"R&amp;D","description":"&lt;p&gt;x&lt;/p&gt;"}`))
	if got.Title != "R&D" || got.Description != "<p>x</p>" {
		t.Errorf("got %+v", got)
	}
	// Markup that is already HTML keeps its escaped text.
	got = parsePage(t, ldPage(`{"@type":"JobPosting","title":"A","description":"<p>use &lt;div&gt;</p>"}`))
	if got.Description != "<p>use &lt;div&gt;</p>" {
		t.Errorf("description %q", got.Description)
	}
}

func TestJobPageRefuses(t *testing.T) {
	for name, page := range map[string]string{
		"no posting":  `<p>hi</p>`,
		"broken JSON": ldPage(`{"@type":"JobPosting","title":"A"`),
		"empty title": ldPage(`{"@type":"JobPosting","title":"  "}`),
	} {
		if got, err := ats.ParseJobPage([]byte(page)); !errors.Is(err, ats.ErrIncomplete) {
			t.Errorf("%s: got %s, %v", name, got, err)
		}
	}
	got := parsePage(t, ldPage(`{broken`, `{"@type":"JobPosting","title":"B"}`))
	if got.Title != "B" {
		t.Errorf("title %q", got.Title)
	}
}

func TestJobPageDeepNesting(t *testing.T) {
	divs := strings.Repeat("<div>", 10000) + strings.Repeat("</div>", 10000)
	graph := strings.Repeat(`{"@graph":[`, 1000) + `{"@type":"JobPosting","title":"A"}` + strings.Repeat(`]}`, 1000)
	for _, page := range []string{divs, ldPage(graph) + divs} {
		// Either answer is good. It must not panic.
		if _, err := ats.ParseJobPage([]byte(page)); err != nil && !errors.Is(err, ats.ErrIncomplete) {
			t.Errorf("err %v", err)
		}
	}
	if got := parsePage(t, ldPage(graph)); got.Title != "A" {
		t.Errorf("title %q", got.Title)
	}
}

// Each page made the microdata reader read the same text a great many times.
func TestJobPageMicrodataHostile(t *testing.T) {
	const posting = `<div itemscope itemtype="https://schema.org/JobPosting">`
	text := strings.Repeat("<p>x</p>", 20_000)
	for name, page := range map[string]string{
		"repeated name":   posting + `<div itemprop="` + strings.Repeat("description ", 100_000) + `">` + text,
		"nested property": posting + strings.Repeat(`<div itemprop="jobLocation">`, 400) + text,
		"nested posting":  strings.Repeat(posting, 400) + text,
	} {
		start := time.Now()
		if _, err := ats.ParseJobPage([]byte(page)); err != nil && !errors.Is(err, ats.ErrIncomplete) {
			t.Errorf("%s: %v", name, err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%s: took %v", name, d)
		}
	}
}

func TestJobPageStreetAddressOnly(t *testing.T) {
	ld := ldPage(`{"@type":"JobPosting","title":"A","jobLocation":[{"address":{"streetAddress":"Pune, MH, IN"}},{"address":{"streetAddress":"1 Main St","addressCountry":"US"}}]}`)
	got := parsePage(t, ld).Locations
	if len(got) != 2 || got[0].City != "Pune, MH, IN" || got[1].City != "" || got[1].Country != "US" {
		t.Errorf("JSON-LD locations: %+v", got)
	}

	got = parsePage(t, `<div itemscope itemtype="http://schema.org/JobPosting"><h1 itemprop="title">A</h1>
		<span itemprop="jobLocation" itemscope itemtype="http://schema.org/Place"><span itemprop="address" itemscope itemtype="http://schema.org/PostalAddress"><meta itemprop="streetAddress" content="IN"></span></span></div>`).Locations
	if len(got) != 1 || got[0].City != "IN" {
		t.Errorf("microdata locations: %+v", got)
	}
}
