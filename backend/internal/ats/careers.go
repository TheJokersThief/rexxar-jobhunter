package ats

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

const (
	maxChildSitemaps = 50
	maxRedirects     = 5
	// A longer wait than this between two requests is not obeyed.
	maxCrawlDelay  = 30 * time.Second
	robotsLifetime = 24 * time.Hour
	// A read that waits longer than this can outlast the 5 minute lease of its
	// queue item, and then a second worker starts it again.
	maxReadTime   = 4 * time.Minute
	challengeWait = 6 * time.Hour
)

// hold stops all requests to a site that refused one. A large board has
// thousands of job pages in the queue, and each one must not ask again.
type hold struct {
	until   time.Time
	blocked bool
}

func (h hold) error(after time.Duration) error {
	limited := &RateLimitedError{After: after}
	if h.blocked {
		return &blockedError{limited}
	}
	return limited
}

// blockedError reads as ErrBlocked, which the user sees as the result of the
// Poll, and also says when the queue can try again.
type blockedError struct{ wait *RateLimitedError }

func (e *blockedError) Error() string   { return ErrBlocked.Error() }
func (e *blockedError) Unwrap() []error { return []error{ErrBlocked, e.wait} }

type cachedRobots struct {
	rules   robotsRules
	fetched time.Time
}

// movedError stops an automatic redirect, so that the target gets the same
// checks and the same wait as the first request.
type movedError struct{ to *url.URL }

func (e *movedError) Error() string { return "ats: moved to " + e.to.String() }

// careersJobs reads the job pages that the sitemap of a company's own careers
// site names.
func (c *Client) careersJobs(ctx context.Context, slug string) ([]Posting, error) {
	if !CareersSlug(slug) {
		return nil, fmt.Errorf("ats: %q is not a careers sitemap", slug)
	}
	i := strings.IndexByte(slug, '/')
	host, path := slug[:i], slug[i:]

	var size int64
	read := func(path string) (bool, []string, error) {
		data, err := c.careersPage(ctx, host, path)
		if err != nil {
			return false, nil, err
		}
		if size += int64(len(data)); size > c.maxBytes() {
			return false, nil, ErrTooLarge
		}
		return parseSitemap(data)
	}
	index, locs, err := read(path)
	if err != nil {
		return nil, err
	}
	if index {
		children := childSitemaps(host, locs)
		if len(children) == 0 {
			return nil, fmt.Errorf("%w: sitemap index without a sitemap on this site", ErrIncomplete)
		}
		if len(children) > maxChildSitemaps {
			return nil, ErrTooLarge
		}
		rules, err := c.robots(ctx, host)
		if err != nil {
			return nil, err
		}
		if time.Duration(len(children))*c.careersEvery(rules) > maxReadTime {
			return nil, fmt.Errorf("%w: the sitemaps of this site take too long to read", ErrTooLarge)
		}
		locs = nil
		for _, child := range children {
			nested, pages, err := read(child)
			if err != nil {
				return nil, err
			}
			if nested {
				return nil, fmt.Errorf("%w: sitemap index in a sitemap index", ErrIncomplete)
			}
			locs = append(locs, pages...)
		}
	}
	rules, err := c.robots(ctx, host)
	if err != nil {
		return nil, err
	}
	return careersPostings(host, locs, rules)
}

// careersDetail reads the job data of one job page.
func (c *Client) careersDetail(ctx context.Context, slug, externalID string) ([]byte, error) {
	// The ID goes directly after the host, so it must not be able to change it.
	if !CareersSlug(slug) || !strings.HasPrefix(externalID, "/") || strings.HasPrefix(externalID, "//") {
		return nil, fmt.Errorf("ats: %q of %q is not a job page", externalID, slug)
	}
	data, err := c.careersPage(ctx, Host("careers", slug), externalID)
	if err != nil {
		return nil, err
	}
	return ParseJobPage(data)
}

// careersPage fetches a page that the robots.txt of the site permits.
func (c *Client) careersPage(ctx context.Context, host, path string) ([]byte, error) {
	rules, err := c.robots(ctx, host)
	if err != nil {
		return nil, err
	}
	return c.careersGet(ctx, host, path, rules)
}

// robots gives the robots.txt rules of a host. A site without the file permits
// all. Any other failure is not a permission.
func (c *Client) robots(ctx context.Context, host string) (robotsRules, error) {
	c.robotsMu.Lock()
	cached, ok := c.robotsCache[host]
	c.robotsMu.Unlock()
	if ok && time.Since(cached.fetched) < robotsLifetime {
		return cached.rules, nil
	}
	data, err := c.careersGet(ctx, host, "/robots.txt", robotsRules{})
	if err != nil && !errors.Is(err, ErrNotFound) {
		return robotsRules{}, fmt.Errorf("ats: robots.txt: %w", err)
	}
	rules := parseRobots(data)
	// The request for the rules did not know the delay that they ask for.
	c.holdOff(careersKey(host), min(rules.delay, maxCrawlDelay))
	c.robotsMu.Lock()
	defer c.robotsMu.Unlock()
	if c.robotsCache == nil {
		c.robotsCache = map[string]cachedRobots{}
	}
	c.robotsCache[host] = cachedRobots{rules, time.Now()}
	return rules, nil
}

func careersKey(host string) string { return "careers:" + host }

// careersEvery is the time between two requests to a site with these rules.
func (c *Client) careersEvery(rules robotsRules) time.Duration {
	return max(c.Pace["careers"], min(rules.delay, maxCrawlDelay))
}

// careersGet fetches one path of a careers site. It follows a redirect only on
// the same host, because the rules and the wait belong to that host.
func (c *Client) careersGet(ctx context.Context, host, path string, rules robotsRules) ([]byte, error) {
	every := c.careersEvery(rules)
	for range maxRedirects {
		if !rules.allowed(path) {
			return nil, fmt.Errorf("%w: robots.txt disallows %s", ErrBlocked, path)
		}
		if err := c.onHold(host); err != nil {
			return nil, err
		}
		if err := c.paceEvery(ctx, careersKey(host), every); err != nil {
			return nil, err
		}
		// The site can refuse another request during the wait.
		if err := c.onHold(host); err != nil {
			return nil, err
		}
		data, err := c.careerSiteDo(ctx, "https://"+host+path, func(req *http.Request, _ []*http.Request) error {
			return &movedError{req.URL}
		})
		var moved *movedError
		if !errors.As(err, &moved) {
			return data, c.careersError(host, err)
		}
		switch to := moved.to; {
		case !strings.EqualFold(to.Host, host):
			return nil, fmt.Errorf("%w: redirect to another host", ErrBlocked)
		case to.Scheme != "https" || to.User != nil:
			return nil, errRedirect
		default:
			path = to.RequestURI()
		}
	}
	return nil, errRedirect
}

// onHold gives the refusal of a site that is still on hold.
func (c *Client) onHold(host string) error {
	c.holdMu.Lock()
	defer c.holdMu.Unlock()
	h := c.held[host]
	if wait := time.Until(h.until); wait > 0 {
		return h.error(wait)
	}
	return nil
}

func (c *Client) setHold(host string, h hold) {
	c.holdMu.Lock()
	defer c.holdMu.Unlock()
	if c.held == nil {
		c.held = map[string]hold{}
	}
	c.held[host] = h
}

// careersError gives the refusals of a careers site their meaning, and puts the
// site on hold.
func (c *Client) careersError(host string, err error) error {
	var limited *RateLimitedError
	if errors.As(err, &limited) {
		c.setHold(host, hold{until: time.Now().Add(limited.After)})
		return err
	}
	var status *statusError
	if !errors.As(err, &status) {
		return err
	}
	switch {
	case status.challenge:
		c.setHold(host, hold{until: time.Now().Add(challengeWait)})
		return &RateLimitedError{After: challengeWait}
	case status.code == http.StatusForbidden:
		h := hold{until: time.Now().Add(challengeWait), blocked: true}
		c.setHold(host, h)
		// The page that was refused waits longer than the hold, so that the
		// other pages go first when it ends.
		return h.error(2 * challengeWait)
	case status.code == http.StatusGone:
		return ErrNotFound
	}
	return err
}

// parseSitemap gives the addresses of a sitemap, and says if they are other
// sitemaps. A document type is refused, because a sitemap has none.
func parseSitemap(data []byte) (index bool, locs []string, err error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := d.Token()
		if err != nil {
			return false, nil, fmt.Errorf("%w: decode sitemap: %w", ErrIncomplete, err)
		}
		switch t := token.(type) {
		case xml.Directive:
			return false, nil, fmt.Errorf("%w: sitemap has a document type", ErrIncomplete)
		case xml.StartElement:
			type entry struct {
				Loc string `xml:"loc"`
			}
			var doc struct {
				URLs     []entry `xml:"url"`
				Sitemaps []entry `xml:"sitemap"`
			}
			var entries *[]entry
			switch t.Name.Local {
			case "urlset":
				entries = &doc.URLs
			case "sitemapindex":
				entries, index = &doc.Sitemaps, true
			default:
				return false, nil, fmt.Errorf("%w: not a sitemap", ErrIncomplete)
			}
			if err := d.DecodeElement(&doc, &t); err != nil {
				return false, nil, fmt.Errorf("%w: decode sitemap: %w", ErrIncomplete, err)
			}
			for _, e := range *entries {
				locs = append(locs, strings.TrimSpace(e.Loc))
			}
			return index, locs, nil
		}
	}
}

// siteURL reads an address that is on this host with https.
func siteURL(host, loc string) (*url.URL, bool) {
	u, err := url.Parse(loc)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.EqualFold(u.Host, host) {
		return nil, false
	}
	return u, true
}

// childSitemaps gives the paths of the sitemaps of an index to read. A site with
// a sitemap for each language repeats its jobs, so English ones are enough.
func childSitemaps(host string, locs []string) []string {
	var all, english []string
	for _, loc := range locs {
		u, ok := siteURL(host, loc)
		if !ok || slices.Contains(all, u.RequestURI()) {
			continue
		}
		all = append(all, u.RequestURI())
		if strings.HasSuffix(u.Path, "-en.xml") || strings.HasSuffix(u.Path, "_en.xml") {
			english = append(english, u.RequestURI())
		}
	}
	if len(english) > 0 {
		return english
	}
	return all
}

// careersPostings makes a posting for each address that is a job page.
func careersPostings(host string, locs []string, rules robotsRules) ([]Posting, error) {
	var out []Posting
	seen := map[string]bool{}
	for _, loc := range locs {
		u, ok := siteURL(host, loc)
		if !ok {
			continue
		}
		id := u.EscapedPath()
		title, ok := jobTitle(id)
		if !ok {
			continue
		}
		if u.RawQuery != "" {
			id += "?" + u.RawQuery
		}
		if seen[id] || !rules.allowed(id) {
			continue
		}
		seen[id] = true
		page := "https://" + host + id
		payload, err := json.Marshal(struct {
			URL   string `json:"url"`
			Title string `json:"title"`
		}{page, title})
		if err != nil {
			return nil, fmt.Errorf("ats: encode job: %w", err)
		}
		if out = append(out, Posting{ExternalID: id, Title: title, URL: page, Payload: payload}); len(out) > maxPostings {
			return nil, ErrTooLarge
		}
	}
	return out, nil
}

var (
	// jobID is a part of a path that is only an ID, such as "JR-164279".
	jobID = regexp.MustCompile(`^[A-Za-z]{0,4}([-_]?[0-9]+)+$`)
	word  = regexp.MustCompile(`\p{L}{3}`)
)

func named(segment string) bool { return !jobID.MatchString(segment) && word.MatchString(segment) }

// jobTitle says that a path is a job page: "job" or "jobs" and then a name. The
// title is the part after it with the most letters, because others are IDs. Some
// sites put the name before "job" and only an ID after it.
func jobTitle(path string) (string, bool) {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return "", false
	}
	segments := strings.Split(path, "/")
	for i, s := range segments[:len(segments)-1] {
		if (s != "job" && s != "jobs") || segments[i+1] == "" {
			continue
		}
		title, most, found := "", -1, false
		for _, segment := range segments[i+1:] {
			segment = unescaped(segment)
			found = found || named(segment)
			letters := 0
			for _, r := range segment {
				if unicode.IsLetter(r) {
					letters++
				}
			}
			if letters > most {
				title, most = segment, letters
			}
		}
		if !found && i > 0 {
			if before := unescaped(segments[i-1]); named(before) {
				title = before
			}
		}
		return strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(title)), true
	}
	return "", false
}

func unescaped(segment string) string {
	if plain, err := url.PathUnescape(segment); err == nil {
		return plain
	}
	return segment
}
