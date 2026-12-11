package ats_test

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
)

//go:embed testdata/personio.xml
var personioFeed string

// personio serves one feed for the English request and one for the request
// without a language, and records the requests.
func personio(t *testing.T, english, fallback string) (*ats.Client, *[]string) {
	t.Helper()
	requests := &[]string{}
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.URL.RequestURI())
		feed := english
		if r.URL.Query().Get("language") == "" {
			feed = fallback
		}
		_, _ = w.Write([]byte(feed))
	})
	c.PersonioURL = c.BaseURL + "/{slug}"
	return c, requests
}

func position(id, title, description string) string {
	if description != "" {
		description = "<jobDescription><name>Role</name><value><![CDATA[" + description + "]]></value></jobDescription>"
	}
	return "<position><id>" + id + "</id><name>" + title + "</name><jobDescriptions>" +
		description + "</jobDescriptions></position>"
}

func feed(positions ...string) string {
	return "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<workzag-jobs>\n" + strings.Join(positions, "\n") + "\n</workzag-jobs>"
}

func TestPersonioJobs(t *testing.T) {
	c, requests := personio(t, personioFeed, "")
	got, err := c.Jobs(context.Background(), "personio", "cardmarket")
	if err != nil || len(got) != 2 {
		t.Fatalf("%d postings, %v", len(got), err)
	}
	first := got[0]
	if first.ExternalID != "2897997" || first.Title != "One Piece and Bandai Games Specialist (all genders)" ||
		first.URL != "https://cardmarket.jobs.personio.de/job/2897997" {
		t.Errorf("posting = %q %q %q", first.ExternalID, first.Title, first.URL)
	}
	// The payload is the element, byte for byte.
	p := string(first.Payload)
	if !strings.HasPrefix(p, "<position>") || !strings.HasSuffix(p, "</position>") || !strings.Contains(personioFeed, p) {
		t.Errorf("payload = %q", p)
	}
	if want := []string{"/cardmarket/xml?language=en"}; !slices.Equal(*requests, want) {
		t.Errorf("requests = %q, want %q", *requests, want)
	}
}

func TestPersonioTakesTheDefaultLanguageWithoutEnglishText(t *testing.T) {
	c, requests := personio(t,
		feed(position("1", "One", "<p>English</p>"), position("2", "Two", ""), position("3", "Three", "")),
		feed(position("1", "Eins", "<p>Deutsch</p>"), position("2", "Zwei", "<p>Nur Deutsch</p>"), position("3", "Drei", "")))
	got, err := c.Jobs(context.Background(), "personio", "acme")
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, p := range got {
		titles = append(titles, p.Title)
	}
	if want := []string{"One", "Zwei", "Three"}; !slices.Equal(titles, want) {
		t.Errorf("titles = %q, want %q", titles, want)
	}
	if want := []string{"/acme/xml?language=en", "/acme/xml"}; !slices.Equal(*requests, want) {
		t.Errorf("requests = %q, want %q", *requests, want)
	}
}

func TestPersonioEmptyBoard(t *testing.T) {
	c, _ := personio(t, feed(), "")
	if got, err := c.Jobs(context.Background(), "personio", "acme"); err != nil || len(got) != 0 {
		t.Errorf("%v %v", got, err)
	}
}

func TestPersonioRefusesFeeds(t *testing.T) {
	for name, body := range map[string]string{
		"not XML":   `{"jobs":[]}`,
		"empty":     "",
		"HTML":      "<html><body></body></html>",
		"cut short": "<workzag-jobs><position><id>1</id></position>",
		"no id":     feed("<position><name>x</name></position>"),
		"bad id":    feed(position("../1", "x", "y")),
		"DTD":       `<!DOCTYPE a [<!ENTITY x "xxxx">]><workzag-jobs></workzag-jobs>`,
		"entity":    feed(position("1", "&x;", "y")),
		"two roots": "<workzag-jobs></workzag-jobs><workzag-jobs></workzag-jobs>",
	} {
		c, _ := personio(t, body, body)
		if _, err := c.Jobs(context.Background(), "personio", "acme"); !errors.Is(err, ats.ErrIncomplete) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestPersonioOverCap(t *testing.T) {
	c, _ := personio(t, feed(), "")
	c.MaxBytes = 5
	if _, err := c.Jobs(context.Background(), "personio", "acme"); !errors.Is(err, ats.ErrTooLarge) {
		t.Errorf("err %v", err)
	}
}

func TestPersonioSlug(t *testing.T) {
	c, requests := personio(t, feed(), "")
	for _, slug := range []string{"", "a.b", "a/b", "evil.com/x", "a@b", "a:80", "-a", "a-", "a_b", "A", strings.Repeat("a", 64)} {
		if _, err := c.Jobs(context.Background(), "personio", slug); err == nil {
			t.Errorf("slug %q was fetched", slug)
		}
		if ats.PersonioSlug(slug) {
			t.Errorf("slug %q is valid", slug)
		}
	}
	if len(*requests) != 0 {
		t.Errorf("requests = %q", *requests)
	}
}
