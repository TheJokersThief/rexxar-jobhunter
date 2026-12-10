package categorise_test

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/categorise"
)

func TestWorkMode(t *testing.T) {
	for _, tc := range []struct {
		title, location, description, want string
	}{
		{title: "Engineer (Remote)", want: "remote"},
		{location: "Remote - EU", want: "remote"},
		{description: "You can WORK FROM HOME.", want: "remote"},
		{description: "A hybrid role.", location: "Remote", want: "hybrid"},
		{description: "This role is on-site.", want: "onsite"},
		{description: "Onsite in Cork.", want: "onsite"},
		{description: "Expect 3 days in the office.", want: "hybrid"},
		{description: "We ask for two days per week in our office.", want: "hybrid"},
		{description: "5 days a week in the office.", want: "onsite"},
		{description: "We build remotely operated, hybridised tools for onsiteness.", want: ""},
		{description: "Nothing is said.", want: ""},
		{description: "This is not a remote role.", want: ""},
		{description: "Not remote. You work on-site.", want: "onsite"},
		{description: "No hybrid or remote work is not available.", want: ""},
		{description: "Remote working is not possible.", want: ""},
		{description: "A non-remote position.", want: ""},
		{description: "We run hybrid cloud and hybrid and multi-cloud estates.", want: ""},
		{description: "Remote sensing and remote procedure calls.", want: ""},
		{description: "Our hybrid-cloud team is remote.", want: "remote"},
		{description: "The onsite interview and on-site gym are great.", want: ""},
		{description: "3 days a week onsite.", want: "hybrid"},
		{description: "3+ days in the office.", want: "hybrid"},
		{description: "Two days per week in-office.", want: "hybrid"},
	} {
		got := categorise.WorkMode(tc.title, []string{tc.location}, tc.description)
		if got != tc.want {
			t.Errorf("WorkMode(%q, %q, %q) = %q, want %q", tc.title, tc.location, tc.description, got, tc.want)
		}
	}
}

// A description uses "hybrid" for many things other than the work arrangement.
func TestWorkModeHybridNeedsContextInDescription(t *testing.T) {
	for _, tc := range []struct {
		title, location, description, want string
	}{
		{location: "Remote, Ireland", description: "Experience with cloud and hybrid architectures.", want: "remote"},
		{location: "Remote, Ireland", description: "Deploy to cloud, hybrid and self-managed environments.", want: "remote"},
		{location: "Remote, Ireland", description: "Lead teams in a remote or hybrid setting.", want: "remote"},
		{description: "Experience with cloud and hybrid architectures.", want: ""},
		{description: "Our customers are hybrid.", want: ""},
		{description: "We train hybrid models.", want: ""},
		{description: "We run hybrid workloads.", want: ""},
		{description: "Your work: cloud, hybrid and edge.", want: ""},
		{title: "Engineer (Hybrid)", want: "hybrid"},
		{title: "Engineer", location: "Dublin - Hybrid", want: "hybrid"},
		{location: "Hybrid", description: "A remote team.", want: "hybrid"},
		{location: "Remote", description: "This is a hybrid role.", want: "hybrid"},
		{description: "We work a hybrid model.", want: "hybrid"},
		{description: "Hybrid working, 2 days in the office.", want: "hybrid"},
		{description: "A hybrid position.", want: "hybrid"},
		{description: "A hybrid job.", want: "hybrid"},
		{description: "We offer hybrid work.", want: "hybrid"},
		{description: "A hybrid schedule.", want: "hybrid"},
		{description: "A hybrid arrangement.", want: "hybrid"},
		{description: "Our hybrid-office policy.", want: "hybrid"},
		{description: "This is hybrid.", want: "hybrid"},
		{description: "This role is hybrid.", want: "hybrid"},
		{description: "Location: Dublin (Hybrid)", want: "hybrid"},
		{description: "Location: Hybrid", want: "hybrid"},
		{description: "Location: Dublin, hybrid", want: "hybrid"},
		{description: "Work type: hybrid", want: "hybrid"},
		{description: "We're hybrid.", want: "hybrid"},
		{description: "We’re hybrid.", want: "hybrid"},
		{description: "We are hybrid.", want: "hybrid"},
		{description: "We are a hybrid-first company.", want: "hybrid"},
		{description: "Offered on a hybrid basis.", want: "hybrid"},
		{description: "We have hybrid roles.", want: "hybrid"},
		{description: "Both are hybrid positions.", want: "hybrid"},
		{description: "Based in Dublin (Hybrid)", want: "hybrid"},
		{description: "The team sits in New York (Hybrid).\nApply now.", want: "hybrid"},
		{description: "About the job\nHybrid\nFull time", want: "hybrid"},
		{description: "We deploy to cloud (hybrid) and on premises.", want: ""},
		{location: "Remote", description: "Experience managing teams in remote or hybrid work environments.", want: "remote"},
		{location: "Remote", description: "You will lead engineers across remote and hybrid teams.", want: "remote"},
	} {
		got := categorise.WorkMode(tc.title, []string{tc.location}, tc.description)
		if got != tc.want {
			t.Errorf("WorkMode(%q, %q, %q) = %q, want %q", tc.title, tc.location, tc.description, got, tc.want)
		}
	}
}

func TestRedFlagEvidence(t *testing.T) {
	desc := strings.Repeat("é ", 100) + "We Work Hard, Play Hard here. " + strings.Repeat("ü ", 100) + "Work hard, play hard."
	got := categorise.RedFlags("Engineer", desc, false)
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	f := got[0]
	if f.ID != "work-hard-play-hard" || f.Severity != "warn" || f.Reason == "" {
		t.Errorf("flag = %+v", f)
	}
	if !utf8.ValidString(f.Evidence) {
		t.Errorf("evidence cuts a rune: %q", f.Evidence)
	}
	if !strings.Contains(f.Evidence, "We Work Hard, Play Hard here.") || len([]rune(f.Evidence)) > 120 {
		t.Errorf("evidence = %q", f.Evidence)
	}
}

func TestRedFlagsReadTitleAndCurlyApostrophe(t *testing.T) {
	got := categorise.RedFlags("Rockstar Engineer", "We’re a family.", false)
	ids := []string{}
	for _, f := range got {
		ids = append(ids, f.ID)
	}
	if strings.Join(ids, ",") != "family,hype-title" {
		t.Errorf("ids = %v", ids)
	}
	if got := categorise.RedFlags("Engineer", "Gurugram office. Familiar tools.", false); len(got) != 0 {
		t.Errorf("part of a word matched: %+v", got)
	}
}

func TestNegatedRedFlag(t *testing.T) {
	if got := categorise.RedFlags("E", "No long hours. This is not commission only, and never nights and weekends.", false); len(got) != 0 {
		t.Errorf("negated: %+v", got)
	}
	got := categorise.RedFlags("E", "No long hours here? We expect long hours.", false)
	if len(got) != 1 || got[0].ID != "long-hours" {
		t.Errorf("later match: %+v", got)
	}
}

func TestCompetitiveSalaryNeedsNoRange(t *testing.T) {
	const text = "We offer a competitive salary."
	if got := categorise.RedFlags("E", text, false); len(got) != 1 || got[0].ID != "competitive-salary" {
		t.Errorf("without range: %+v", got)
	}
	if got := categorise.RedFlags("E", text, true); len(got) != 0 {
		t.Errorf("with structured salary: %+v", got)
	}
	if got := categorise.RedFlags("E", "A competitive base salary.", false); len(got) != 1 {
		t.Errorf("base salary: %+v", got)
	}
	for _, r := range []string{"USD 100,000 - USD 120,000", "100k-120k EUR", "$100,000 - $120,000", "€60k to €70k", "£50,000–60,000"} {
		if got := categorise.RedFlags("E", text+" The range is "+r+".", false); len(got) != 0 {
			t.Errorf("with %q: %+v", r, got)
		}
	}
}

func TestShippedListsAreValid(t *testing.T) {
	workMode, redFlags := categorise.Lists()
	if _, err := categorise.Load(workMode, redFlags); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRejectsBadLists(t *testing.T) {
	workMode, redFlags := categorise.Lists()
	for name, bad := range map[string]string{
		"empty":           "flags: []",
		"unknown key":     "flags: [{id: a, reason: r, severity: info, phrase: [x]}]",
		"no id":           "flags: [{reason: r, severity: info, phrases: [x]}]",
		"no reason":       "flags: [{id: a, severity: info, phrases: [x]}]",
		"severity":        "flags: [{id: a, reason: r, severity: bad, phrases: [x]}]",
		"no matcher":      "flags: [{id: a, reason: r, severity: info}]",
		"duplicate id":    "flags: [{id: a, reason: r, severity: info, phrases: [x]}, {id: a, reason: r, severity: info, phrases: [y]}]",
		"bad pattern":     "flags: [{id: a, reason: r, severity: info, patterns: ['(']}]",
		"bad unless":      "flags: [{id: a, reason: r, severity: info, phrases: [x], unless: '('}]",
		"punctuated edge": "flags: [{id: a, reason: r, severity: info, phrases: ['c++']}]",
		"empty match":     "flags: [{id: a, reason: r, severity: info, patterns: ['x*']}]",
	} {
		if _, err := categorise.Load(workMode, []byte(bad)); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	for _, bad := range []string{"{}", "hybrid: {phrases: [h]}", "hybird: {phrases: [h]}"} {
		if _, err := categorise.Load([]byte(bad), redFlags); err == nil {
			t.Errorf("work mode %q: loaded", bad)
		}
	}
}

func TestRedFlagEvidenceIsCutAtWordLimits(t *testing.T) {
	text := "Everything about collaboration matters tremendously and we are a family of " +
		"extraordinarily passionate professionals everywhere internationally"
	got := categorise.RedFlags("E", text, false)
	if len(got) != 1 {
		t.Fatalf("flags = %+v", got)
	}
	words := strings.Fields(text)
	for _, w := range strings.Fields(got[0].Evidence) {
		if !slices.Contains(words, w) {
			t.Errorf("evidence cuts a word: %q", got[0].Evidence)
		}
	}
	if !strings.Contains(got[0].Evidence, "we are a family of") {
		t.Errorf("evidence = %q", got[0].Evidence)
	}
}

func TestMissingSalaryRangeIsNotAWarning(t *testing.T) {
	got := categorise.RedFlags("E", "We offer a competitive salary.", false)
	if len(got) != 1 || got[0].Severity != "info" {
		t.Errorf("flags = %+v", got)
	}
}
