package ats_test

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
)

//go:embed testdata/teamtailor.rss
var teamtailorFeed string

// careerSites sends the requests for every host to one TLS test server.
func careerSites(t *testing.T, h http.HandlerFunc) *ats.Client {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // The test certificate has other names.
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	return &ats.Client{CareerSiteTransport: tr}
}

// rssPage makes an RSS page of the items with these numbers.
func rssPage(ids ...int) string {
	var b strings.Builder
	b.WriteString(`<rss xmlns:tt="https://teamtailor.com/locations"><channel>`)
	for _, id := range ids {
		fmt.Fprintf(&b, `<item><title>T%d</title><link>https://careers.example.com/jobs/%d-t</link><guid>g%d</guid></item>`, id, id, id)
	}
	b.WriteString(`</channel></rss>`)
	return b.String()
}

// pages serves a board as the feed does, with at most size items at a time.
func pages(t *testing.T, size int, board func(request int) []int) (*ats.Client, *[]string) {
	t.Helper()
	requests := &[]string{}
	return careerSites(t, func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.Host+r.URL.RequestURI())
		ids := board(len(*requests))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		offset = min(offset, len(ids))
		_, _ = fmt.Fprint(w, rssPage(ids[offset:min(offset+size, len(ids))]...))
	}), requests
}

func ids(got []ats.Posting) []string {
	var out []string
	for _, p := range got {
		out = append(out, p.ExternalID)
	}
	return out
}

func TestTeamtailorJobs(t *testing.T) {
	var agent string
	c := careerSites(t, func(w http.ResponseWriter, r *http.Request) {
		agent = r.UserAgent()
		if r.URL.Query().Get("offset") == "0" {
			_, _ = fmt.Fprint(w, teamtailorFeed)
			return
		}
		// The last item again, for the overlap.
		i := strings.LastIndex(teamtailorFeed, "<item>")
		_, _ = fmt.Fprint(w, `<rss xmlns:tt="https://teamtailor.com/locations"><channel>`+teamtailorFeed[i:])
	})
	got, err := c.Jobs(t.Context(), "teamtailor", "careers.example.com")
	if err != nil || len(got) != 2 {
		t.Fatalf("%d postings, %v", len(got), err)
	}
	p := got[1]
	// The feed cannot choose the host of a link.
	if p.ExternalID != "22222222-2222-4222-8222-222222222222" || p.Title != "Account Executive" ||
		p.URL != "https://careers.example.com/jobs/1002-account-executive" ||
		!strings.HasPrefix(string(p.Payload), "<item>") || !strings.HasSuffix(string(p.Payload), "</item>") {
		t.Errorf("posting = %+v", p)
	}
	if agent != "rexxar-jobhunter" {
		t.Errorf("User-Agent %q", agent)
	}
}

func TestTeamtailorReadsEveryPage(t *testing.T) {
	c, requests := pages(t, 3, func(int) []int { return []int{1, 2, 3, 4, 5} })
	got, err := c.Jobs(t.Context(), "teamtailor", "careers.example.com")
	if err != nil || !slices.Equal(ids(got), []string{"g1", "g2", "g3", "g4", "g5"}) {
		t.Fatalf("%v, %v", ids(got), err)
	}
	want := []string{
		"careers.example.com/jobs.rss?per_page=100&offset=0",
		"careers.example.com/jobs.rss?per_page=100&offset=2",
		"careers.example.com/jobs.rss?per_page=100&offset=4",
	}
	if !slices.Equal(*requests, want) {
		t.Errorf("requests %v", *requests)
	}
}

func TestTeamtailorEmptyBoard(t *testing.T) {
	c, _ := pages(t, 3, func(int) []int { return nil })
	if got, err := c.Jobs(t.Context(), "teamtailor", "careers.example.com"); err != nil || len(got) != 0 {
		t.Fatalf("%v, %v", got, err)
	}
}

func TestTeamtailorRefusesAPartialBoard(t *testing.T) {
	for name, board := range map[string]func(int) []int{
		"a Job left between pages": func(n int) []int {
			if n == 1 {
				return []int{1, 2, 3, 4, 5}
			}
			return []int{2, 3, 4, 5}
		},
		"a Job arrived between pages": func(n int) []int {
			if n == 1 {
				return []int{1, 2, 3, 4, 5}
			}
			return []int{9, 1, 2, 3, 4, 5}
		},
		"the board went empty": func(n int) []int {
			if n == 1 {
				return []int{1, 2, 3, 4, 5}
			}
			return nil
		},
		"one Job twice": func(int) []int { return []int{1, 2, 1} },
	} {
		c, _ := pages(t, 3, board)
		if got, err := c.Jobs(t.Context(), "teamtailor", "careers.example.com"); !errors.Is(err, ats.ErrIncomplete) {
			t.Errorf("%s: %v, %v", name, ids(got), err)
		}
	}
}

func TestTeamtailorRefusesBadFeeds(t *testing.T) {
	ns := ` xmlns:tt="https://teamtailor.com/locations"`
	for name, body := range map[string]string{
		"empty":           "",
		"a web page":      "<html><body>Checking your browser</body></html>",
		"another RSS":     "<rss><channel></channel></rss>",
		"cut short":       rssPage(1)[:100],
		"a document type": `<!DOCTYPE rss [<!ENTITY a "b">]><rss` + ns + `><channel/></rss>`,
		"an entity":       `<rss` + ns + `><channel><item><title>&a;</title></item></channel></rss>`,
		"no guid":         `<rss` + ns + `><channel><item><link>https://a.example/jobs/1-t</link></item></channel></rss>`,
		"a foreign link":  `<rss` + ns + `><channel><item><link>https://a.example/login</link><guid>g</guid></item></channel></rss>`,
	} {
		c := careerSites(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, body) })
		if _, err := c.Jobs(t.Context(), "teamtailor", "careers.example.com"); !errors.Is(err, ats.ErrIncomplete) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTeamtailorStatusAndSize(t *testing.T) {
	status := http.StatusTooManyRequests
	c := careerSites(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, rssPage(1, 2, 3))
	})
	var limited *ats.RateLimitedError
	if _, err := c.Jobs(t.Context(), "teamtailor", "careers.example.com"); !errors.As(err, &limited) {
		t.Errorf("429: %v", err)
	}
	status, c.MaxBytes = http.StatusOK, 100
	if _, err := c.Jobs(t.Context(), "teamtailor", "careers.example.com"); !errors.Is(err, ats.ErrTooLarge) {
		t.Errorf("size: %v", err)
	}
}

func TestTeamtailorFollowsOnlySafeRedirects(t *testing.T) {
	for _, to := range []string{
		"http://careers.example.com/jobs.rss",
		"https://127.0.0.1/jobs.rss",
		"https://[::1]/jobs.rss",
		"https://localhost/jobs.rss",
		"https://careers.example.com:8443/jobs.rss",
		"https://user@other.example.com/jobs.rss",
	} {
		requests := 0
		c := careerSites(t, func(w http.ResponseWriter, r *http.Request) {
			requests++
			http.Redirect(w, r, to, http.StatusFound)
		})
		if _, err := c.Jobs(t.Context(), "teamtailor", "careers.example.com"); err == nil || requests != 1 {
			t.Errorf("%s: %d requests, %v", to, requests, err)
		}
	}
}

func TestCareerSiteSlug(t *testing.T) {
	for _, slug := range []string{"careers.cloudsmith.com", "acme.teamtailor.com", "jobs.xn--bcher-kva.example"} {
		if !ats.CareerSite(slug) {
			t.Errorf("%q refused", slug)
		}
	}
	for _, slug := range []string{
		"", "acme", "localhost", "127.0.0.1", "10.0.0.1", "[::1]", "::1", "0x7f.0.0.0x1", "a.localhost", "db.internal",
		"nas.local", "router.home.arpa", "example.com.", "example.com:443", "a@example.com", "example.com/x", "Example.com", "a..com",
	} {
		if ats.CareerSite(slug) {
			t.Errorf("%q accepted", slug)
		}
		c := &ats.Client{}
		if _, err := c.Jobs(t.Context(), "teamtailor", slug); err == nil {
			t.Errorf("fetched %q", slug)
		}
	}
}
