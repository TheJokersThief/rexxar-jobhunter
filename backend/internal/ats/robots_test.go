package ats

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRobots(t *testing.T) {
	const careers = "User-agent: *\nDisallow: /\nAllow: /careers"
	for _, c := range []struct {
		name, robots, path string
		want               bool
	}{
		{"allowed prefix", careers, "/careers/job/1", true},
		{"refused", careers, "/x", false},
		{"empty file", "", "/x", true},
		{"empty disallow", "User-agent: *\nDisallow:", "/x", true},
		{"wildcard refuses", "User-agent: *\nDisallow: */apply", "/us/en/apply", false},
		{"wildcard allows", "User-agent: *\nDisallow: */apply", "/us/en/job/1", true},
		{"anchor allows", "User-agent: *\nAllow: /$\nDisallow: /", "/", true},
		{"anchor refuses", "User-agent: *\nAllow: /$\nDisallow: /", "/a", false},
		{"anchor after wildcard", "User-agent: *\nDisallow: /*.pdf$", "/a.pdf.pdf", false},
		{"anchor not at end", "User-agent: *\nDisallow: /*.pdf$", "/a.pdf?x", true},
		{"query", "User-agent: *\nDisallow: /*?lang=", "/job?lang=de", false},
		{"longest wins", "User-agent: *\nAllow: /a\nDisallow: /a/b", "/a/b/c", false},
		{"tie allows", "User-agent: *\nDisallow: /a\nAllow: /a", "/a", true},
		{"own group replaces", "User-agent: *\nDisallow: /\n\nUser-agent: Rexxar-Jobhunter\nDisallow: /b", "/a", true},
		{"own group applies", "User-agent: *\nDisallow: /\n\nUser-agent: rexxar-jobhunter\nDisallow: /b", "/b", false},
		{"shared group", "User-agent: rexxar-jobhunter\nUser-agent: other\nDisallow: /a", "/a", false},
		{"other bot", "User-agent: bedrockbot\nDisallow: /", "/a", true},
		{"other bot beside all", "User-agent: *\nDisallow: /b\nUser-agent: bedrockbot\nDisallow: /", "/a", true},
		{"merged groups", "User-agent: *\nDisallow: /a\nUser-agent: x\nDisallow: /\nUser-agent: *\nDisallow: /b", "/b", false},
		{"comments and CRLF", "# hi\r\nUser-agent: * # all\r\nSitemap: https://a.example/s.xml\r\nDisallow: /a # no\r\n", "/a", false},
		{"byte order mark", "\xef\xbb\xbfUser-agent: *\nDisallow: /", "/a", false},
		{"percent encoding", "User-agent: *\nDisallow: /caf%c3%a9/%7Ejoe", "/café/~joe", false},
	} {
		if got := parseRobots([]byte(c.robots)).allowed(c.path); got != c.want {
			t.Errorf("%s: allowed(%q) = %v", c.name, c.path, got)
		}
	}
	for robots, want := range map[string]time.Duration{
		"User-agent: *\nCrawl-delay: 5":   5 * time.Second,
		"User-agent: *\nCrawl-delay: 0.5": 500 * time.Millisecond,
		"User-agent: *\nCrawl-delay: -1":  0,
		"User-agent: *\nCrawl-delay: NaN": 0,
		"User-agent: x\nCrawl-delay: 5":   0,
		"":                                0,
	} {
		if got := parseRobots([]byte(robots)).delay; got != want {
			t.Errorf("%q: delay %v, want %v", robots, got, want)
		}
	}
}

func TestRobotsHostile(t *testing.T) {
	start := time.Now()
	rules := parseRobots([]byte("User-agent: *\nDisallow: /" + strings.Repeat("*a", 10000) + "b"))
	if !rules.allowed("/" + strings.Repeat("a", 10000)) {
		t.Error("refused")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
}

func TestRobotsLargeFile(t *testing.T) {
	head := "User-agent: *\nDisallow: /a\n"
	filler := strings.Repeat("# filler\n", (robotsMaxBytes-len(head)-100)/9)
	// The limit falls inside this rule, which must not become "Disallow: /".
	pad := "#" + strings.Repeat(" ", robotsMaxBytes-len(head)-len(filler)-len("#\nDisallow: /")) + "\n"
	rules := parseRobots([]byte(head + filler + pad + "Disallow: /private\nDisallow: /late\n"))
	for path, want := range map[string]bool{"/a": false, "/other": true, "/late": true} {
		if got := rules.allowed(path); got != want {
			t.Errorf("allowed(%q) = %v", path, got)
		}
	}

	start := time.Now()
	rules = parseRobots([]byte("User-agent: *\nDisallow: /" + strings.Repeat("*", 400_000) + "z"))
	for range 10_000 {
		if !rules.allowed("/job/1") {
			t.Fatal("refused")
		}
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestCareersIndexTooSlowToRead(t *testing.T) {
	const host = "careers.example.com"
	var children strings.Builder
	for i := range 9 {
		fmt.Fprintf(&children, "<sitemap><loc>https://%s/%d.xml</loc></sitemap>", host, i)
	}
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = fmt.Fprintf(w, "<sitemapindex>%s</sitemapindex>", children.String())
	}))
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // The test certificate has other names.
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	// The rules are cached, so that the first request does not wait.
	c := &Client{CareerSiteTransport: tr, robotsCache: map[string]cachedRobots{
		host: {robotsRules{delay: 30 * time.Second}, time.Now()},
	}}
	if _, err := c.Jobs(t.Context(), "careers", host+"/sitemap.xml"); !errors.Is(err, ErrTooLarge) || requests != 1 {
		t.Errorf("%d requests, %v", requests, err)
	}
}
