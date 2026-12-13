package companyapi_test

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/companyapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func seeded(t *testing.T, db *store.Store) []store.Company {
	t.Helper()
	if err := companyapi.Seed(t.Context(), db); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	companies, err := db.ListCompanies(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return companies
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestSeedNeverHasPalantir(t *testing.T) {
	for _, c := range seeded(t, openStore(t)) {
		if strings.Contains(strings.ToLower(c.Name+" "+c.Slug), "palantir") {
			t.Errorf("the list has %q (%s)", c.Name, c.Slug)
		}
	}
}

// Workday blocks automated access, so such a board could never be read.
func TestSeedHasNoWorkdayHost(t *testing.T) {
	careers := 0
	for _, c := range seeded(t, openStore(t)) {
		if c.ATSKind != store.Careers {
			continue
		}
		careers++
		host, _, _ := strings.Cut(c.Slug, "/")
		if ats.WorkdayHost(host) {
			t.Errorf("the list has %q on the Workday host %s", c.Name, host)
		}
	}
	if careers != 8 {
		t.Errorf("%d careers sites, want 8", careers)
	}
}

func TestSeedFillsAnEmptyServer(t *testing.T) {
	db := openStore(t)
	companies := seeded(t, db)
	if len(companies) != 312 {
		t.Fatalf("%d Companies, want 312", len(companies))
	}
	// These names are written this way by their owners.
	lowercase := map[string]bool{"charity: water": true, "incident.io": true, "n8n": true, "nClouds": true, "trivago": true, "vCluster Labs": true}
	names := map[string]string{}
	for _, c := range companies {
		names[string(c.ATSKind)+"/"+c.Slug] = c.Name
		if !lowercase[c.Name] && c.Name != "1Password" && c.Name != "15Five" && !unicode.IsUpper([]rune(c.Name)[0]) {
			t.Errorf("name %q has no capital", c.Name)
		}
	}
	for board, want := range map[string]string{
		"greenhouse/gitlab": "GitLab", "greenhouse/mongodb": "MongoDB", "ashby/1password": "1Password",
		"ashby/goteleport": "Teleport", "ashby/incident": "incident.io", "lever/envato-2": "Envato",
		"personio/cardmarket": "Cardmarket", "workable/zyte": "Zyte",
		"teamtailor/careers.cloudsmith.com": "Cloudsmith", "teamtailor/careers.spacelift.io": "Spacelift", "smartrecruiters/nagarro1": "Nagarro",
		"careers/careers.adobe.com/us/en/sitemap.xml": "Adobe", "careers/jobs.nvidia.com/careers/sitemap.xml": "NVIDIA",
	} {
		if names[board] != want {
			t.Errorf("%s = %q, want %q", board, names[board], want)
		}
	}
	// The scheduler queues the Polls, and spreads them over time.
	stats, err := db.QueueStats(t.Context())
	if err != nil || stats.Depth != 0 {
		t.Errorf("queue depth = %d, %v, want 0", stats.Depth, err)
	}
	if again := seeded(t, db); len(again) != 312 {
		t.Errorf("%d Companies after a second start, want 312", len(again))
	}
}

func TestSeedLeavesAServerWithACompanyAlone(t *testing.T) {
	db := openStore(t)
	c, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "Mine", ATSKind: store.Greenhouse, Slug: "mine"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetCompanyEnabled(t.Context(), c.ID, false); err != nil {
		t.Fatal(err)
	}
	if got := seeded(t, db); len(got) != 1 || got[0].Enabled {
		t.Errorf("Companies = %+v, want only the disabled one", got)
	}
}
