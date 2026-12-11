package companyapi

import (
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestTeamtailorBoardURLs(t *testing.T) {
	for url, want := range map[string][2]string{
		"https://Acme.teamtailor.com":                      {"acme.teamtailor.com", "acme"},
		"https://acme.teamtailor.com/jobs":                 {"acme.teamtailor.com", "acme"},
		"https://careers.example.com/jobs/":                {"careers.example.com", "careers.example.com"},
		"https://careers.example.com/jobs.rss?per_page=5":  {"careers.example.com", "careers.example.com"},
		"https://careers.example.com/en-GB/jobs/12-go-dev": {"careers.example.com", "careers.example.com"},
	} {
		got, err := parseBoardURL(url)
		if err != nil || got != (boardRef{kind: store.Teamtailor, slug: want[0], name: want[1]}) {
			t.Errorf("%s = %+v, %v", url, got, err)
		}
	}
	for _, url := range []string{
		"http://careers.example.com/jobs",
		"https://careers.example.com",
		"https://careers.example.com/about",
		"https://careers.example.com:8443/jobs",
		"https://user@careers.example.com/jobs",
		"https://127.0.0.1/jobs",
		"https://[::1]/jobs",
		"https://localhost/jobs",
		"https://metadata.google.internal/jobs",
		"https://boards.greenhouse.io./jobs",
		"https://evil.greenhouse.io/jobs",
	} {
		if got, err := parseBoardURL(url); err == nil {
			t.Errorf("%s = %+v, want an error", url, got)
		}
	}
}
