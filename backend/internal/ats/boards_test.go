package ats_test

import (
	"context"
	"errors"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
)

func TestLeverAndAshbyOverCap(t *testing.T) {
	c := serve(t, body(`[{"id":"1"}]`))
	c.LeverURL, c.AshbyURL, c.MaxBytes = c.BaseURL, c.BaseURL, 5
	for _, kind := range []string{"lever", "ashby"} {
		if _, err := c.Jobs(context.Background(), kind, "a"); !errors.Is(err, ats.ErrTooLarge) {
			t.Errorf("%s: err %v", kind, err)
		}
	}
}

func TestEmptyLeverAndAshbyBoards(t *testing.T) {
	for kind, b := range map[string]string{"lever": `[]`, "ashby": `{"jobs":[]}`} {
		c := serve(t, body(b))
		c.LeverURL, c.AshbyURL = c.BaseURL, c.BaseURL
		if got, err := c.Jobs(context.Background(), kind, "a"); err != nil || len(got) != 0 {
			t.Errorf("%s: %v %v", kind, got, err)
		}
	}
}

func TestHost(t *testing.T) {
	for _, tt := range []struct{ kind, slug, want string }{
		{"greenhouse", "a", "boards-api.greenhouse.io"},
		{"lever", "a", "api.lever.co"},
		{"lever", "eu:a", "api.eu.lever.co"},
		{"ashby", "a", "api.ashbyhq.com"},
		{"personio", "a", "jobs.personio.de"},
		{"workable", "a", "apply.workable.com"},
		{"smartrecruiters", "a", "api.smartrecruiters.com"},
		{"teamtailor", "careers.example.com", "teamtailor.com"},
		{"other", "a", ""},
	} {
		if got := ats.Host(tt.kind, tt.slug); got != tt.want {
			t.Errorf("Host(%q, %q) = %q, want %q", tt.kind, tt.slug, got, tt.want)
		}
	}
}
