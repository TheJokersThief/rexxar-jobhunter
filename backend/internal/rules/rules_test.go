package rules_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
)

var now = time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

func set(r ...*rulesv1.Rule) *rulesv1.RuleSet {
	return &rulesv1.RuleSet{Name: "test", SchemaVersion: rules.SchemaVersion, Rules: r}
}

func age(days int32) *rulesv1.Rule {
	return &rulesv1.Rule{Criterion: &rulesv1.Rule_Age{Age: &rulesv1.AgeCriterion{MaxDays: days}}}
}

func location(c *rulesv1.LocationCriterion) *rulesv1.Rule {
	return &rulesv1.Rule{Criterion: &rulesv1.Rule_Location{Location: c}}
}

func title(not bool, values ...string) *rulesv1.Rule {
	return &rulesv1.Rule{Criterion: &rulesv1.Rule_Title{Title: &rulesv1.TitleCriterion{Values: values, NotContains: not}}}
}

func listed() *rulesv1.Rule {
	return &rulesv1.Rule{Criterion: &rulesv1.Rule_Salary{Salary: &rulesv1.SalaryCriterion{}}}
}

func atLeast(amount int64, currency string) *rulesv1.Rule {
	return &rulesv1.Rule{Criterion: &rulesv1.Rule_Salary{Salary: &rulesv1.SalaryCriterion{MinAmount: &amount, Currency: currency}}}
}

func category(d rulesv1.CategoryDimension, values ...string) *rulesv1.Rule {
	return &rulesv1.Rule{Criterion: &rulesv1.Rule_Category{Category: &rulesv1.CategoryCriterion{Dimension: d, Values: values}}}
}

func severity(s rulesv1.RedFlagSeverity) *rulesv1.Rule {
	return &rulesv1.Rule{Criterion: &rulesv1.Rule_RedFlag{RedFlag: &rulesv1.RedFlagCriterion{
		Match: &rulesv1.RedFlagCriterion_MinSeverity{MinSeverity: s},
	}}}
}

func flagID(id string) *rulesv1.Rule {
	return &rulesv1.Rule{Criterion: &rulesv1.Rule_RedFlag{RedFlag: &rulesv1.RedFlagCriterion{
		Match: &rulesv1.RedFlagCriterion_FlagId{FlagId: id},
	}}}
}

func require(r *rulesv1.Rule) *rulesv1.Rule {
	r.Kind = rulesv1.RuleKind_RULE_KIND_REQUIRE
	return r
}

func exclude(r *rulesv1.Rule) *rulesv1.Rule {
	r.Kind = rulesv1.RuleKind_RULE_KIND_EXCLUDE
	return r
}

func weight(n int32, r *rulesv1.Rule) *rulesv1.Rule {
	r.Kind, r.Weight = rulesv1.RuleKind_RULE_KIND_WEIGHT, n
	return r
}

func unknownToo(r *rulesv1.Rule) *rulesv1.Rule {
	r.IncludeUnknown = true
	return r
}

func TestCriteria(t *testing.T) {
	pay := func(lo, hi int64, currency, period string) rules.Job {
		j := rules.Job{SalaryCurrency: currency, SalaryPeriod: period}
		if lo > 0 {
			j.SalaryMin = &lo
		}
		if hi > 0 {
			j.SalaryMax = &hi
		}
		return j
	}
	at := func(l ...rules.Location) rules.Job { return rules.Job{WorkMode: "onsite", Locations: l} }
	london := rules.Location{Raw: "London, England, United Kingdom", City: "London", Country: "United Kingdom"}
	flagged := func(f ...rules.RedFlag) rules.Job { return rules.Job{RedFlags: f} }
	warn := rules.RedFlag{ID: "family", Severity: "warn"}

	const (
		match = rules.Matched
		miss  = rules.NotMatched
		dunno = rules.Unknown
	)
	workMode := rulesv1.CategoryDimension_CATEGORY_DIMENSION_WORK_MODE
	maturity := rulesv1.CategoryDimension_CATEGORY_DIMENSION_MATURITY
	employment := rulesv1.CategoryDimension_CATEGORY_DIMENSION_EMPLOYMENT_TYPE

	tests := []struct {
		name string
		rule *rulesv1.Rule
		job  rules.Job
		want rules.Outcome
	}{
		{"age newer", age(7), rules.Job{AgeBasis: now.Add(-day)}, match},
		{"age at the limit", age(7), rules.Job{AgeBasis: now.Add(-7 * day)}, match},
		{"age past the limit", age(7), rules.Job{AgeBasis: now.Add(-7*day - time.Second)}, miss},
		{"age in the future", age(7), rules.Job{AgeBasis: now.Add(day)}, match},
		{"age unknown", age(7), rules.Job{}, dunno},

		{"country", location(&rulesv1.LocationCriterion{Countries: []string{"united kingdom"}}), at(london), match},
		{"country is not a substring", location(&rulesv1.LocationCriterion{Countries: []string{"United"}}), at(london), miss},
		{"country of second location", location(&rulesv1.LocationCriterion{Countries: []string{"United Kingdom"}}), at(rules.Location{Raw: "Paris", Country: "France"}, london), match},
		{"country not given", location(&rulesv1.LocationCriterion{Countries: []string{"France"}}), at(rules.Location{Raw: "Paris"}), dunno},
		{"city", location(&rulesv1.LocationCriterion{Cities: []string{"LONDON"}}), at(london), match},
		{"other city", location(&rulesv1.LocationCriterion{Cities: []string{"Leeds"}}), at(london), miss},
		{"city not given", location(&rulesv1.LocationCriterion{Cities: []string{"Leeds"}}), at(rules.Location{Raw: "UK"}), dunno},
		{"text", location(&rulesv1.LocationCriterion{Texts: []string{"england"}}), at(london), match},
		{"text missing", location(&rulesv1.LocationCriterion{Texts: []string{"Berlin"}}), at(london), miss},
		{"any entry is enough", location(&rulesv1.LocationCriterion{Countries: []string{"France"}, Texts: []string{"England"}}), at(london), match},
		{"no locations", location(&rulesv1.LocationCriterion{Texts: []string{"Berlin"}}), at(), dunno},
		{"remote allowed", location(&rulesv1.LocationCriterion{Texts: []string{"Berlin"}, AllowRemote: true}), rules.Job{WorkMode: "remote"}, match},
		{"remote not allowed", location(&rulesv1.LocationCriterion{Texts: []string{"Berlin"}}), rules.Job{WorkMode: "remote", Locations: []rules.Location{london}}, miss},
		{"remote only, onsite job", location(&rulesv1.LocationCriterion{AllowRemote: true}), at(london), miss},
		{"remote only, mode unknown", location(&rulesv1.LocationCriterion{AllowRemote: true}), rules.Job{WorkMode: "unknown"}, dunno},
		{"elsewhere, mode unknown", location(&rulesv1.LocationCriterion{Texts: []string{"Berlin"}, AllowRemote: true}), rules.Job{Locations: []rules.Location{london}}, dunno},

		{"title contains", title(false, "engineer"), rules.Job{Title: "Staff Engineer"}, match},
		{"title with a Greek final sigma", title(false, "οδος"), rules.Job{Title: "ΟΔΟΣ"}, match},
		{"title contains any", title(false, "nurse", "staff"), rules.Job{Title: "Staff Engineer"}, match},
		{"title lacks", title(false, "nurse"), rules.Job{Title: "Staff Engineer"}, miss},
		{"title text is not a pattern", title(false, "eng.*"), rules.Job{Title: "Staff Engineer"}, miss},
		{"title not contains", title(true, "manager"), rules.Job{Title: "Staff Engineer"}, match},
		{"title not contains, but does", title(true, "manager", "staff"), rules.Job{Title: "Staff Engineer"}, miss},
		{"title unknown", title(false, "engineer"), rules.Job{}, dunno},
		{"title unknown, negated", title(true, "engineer"), rules.Job{}, dunno},

		{"salary listed", listed(), pay(1, 2, "USD", ""), match},
		{"salary one bound", listed(), pay(0, 2, "", ""), match},
		{"salary not listed", listed(), rules.Job{}, miss},
		{"minimum reached by the top", atLeast(100, "USD"), pay(80, 100, "USD", ""), match},
		{"minimum above the top", atLeast(101, "USD"), pay(80, 100, "USD", "year"), miss},
		{"minimum with only a lower bound", atLeast(80, "USD"), pay(80, 0, "USD", ""), match},
		{"lower bound under the minimum, no top", atLeast(90, "USD"), pay(80, 0, "USD", ""), dunno},
		{"currency case", atLeast(90, "usd"), pay(80, 100, "USD", ""), match},
		{"other currency", atLeast(90, "EUR"), pay(80, 100, "USD", ""), dunno},
		{"no currency", atLeast(90, "EUR"), pay(80, 100, "", ""), dunno},
		{"other period", atLeast(90, "USD"), pay(80, 100, "USD", "hour"), dunno},
		{"no salary with a minimum", atLeast(90, "USD"), rules.Job{}, dunno},

		{"work mode", category(workMode, "hybrid", "remote"), rules.Job{WorkMode: "remote"}, match},
		{"work mode differs", category(workMode, "remote"), rules.Job{WorkMode: "onsite"}, miss},
		{"work mode unknown", category(workMode, "remote"), rules.Job{WorkMode: "unknown"}, dunno},
		{"maturity", category(maturity, "scale-up"), rules.Job{Maturity: "scale-up"}, match},
		{"maturity empty", category(maturity, "startup"), rules.Job{}, dunno},
		{"employment type", category(employment, "full_time"), rules.Job{EmploymentType: "full_time"}, match},
		{"employment type differs", category(employment, "intern"), rules.Job{EmploymentType: "full_time"}, miss},

		{"severity equal", severity(rulesv1.RedFlagSeverity_RED_FLAG_SEVERITY_WARN), flagged(warn), match},
		{"severity above", severity(rulesv1.RedFlagSeverity_RED_FLAG_SEVERITY_INFO), flagged(warn), match},
		{"severity below", severity(rulesv1.RedFlagSeverity_RED_FLAG_SEVERITY_HIGH), flagged(warn), miss},
		{"no flags", severity(rulesv1.RedFlagSeverity_RED_FLAG_SEVERITY_INFO), rules.Job{}, miss},
		{"flag id", flagID("family"), flagged(warn), match},
		{"other flag id", flagID("long-hours"), flagged(warn), miss},
		{"dismissed by id", flagID("family"), flagged(rules.RedFlag{ID: "family", Severity: "warn", Dismissed: true}), miss},
		{"dismissed by severity", severity(rulesv1.RedFlagSeverity_RED_FLAG_SEVERITY_INFO), flagged(rules.RedFlag{ID: "family", Severity: "high", Dismissed: true}), miss},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// A weight Rule keeps the Job whatever the outcome is.
			got, err := rules.Evaluate(set(weight(1, tc.rule)), []rules.Job{tc.job}, now)
			if err != nil {
				t.Fatal(err)
			}
			if got[0].Matches[0].Outcome != tc.want {
				t.Errorf("outcome = %v, want %v", got[0].Matches[0].Outcome, tc.want)
			}
		})
	}
}

func TestKindsAndUnknown(t *testing.T) {
	yes := rules.Job{Title: "Engineer"}
	no := rules.Job{Title: "Nurse"}
	unknown := rules.Job{}
	r := func() *rulesv1.Rule { return title(false, "engineer") }

	tests := []struct {
		name  string
		rule  *rulesv1.Rule
		job   rules.Job
		kept  bool
		score int
	}{
		{"require match", require(r()), yes, true, 0},
		{"require miss", require(r()), no, false, 0},
		{"require unknown", require(r()), unknown, false, 0},
		{"require unknown included", unknownToo(require(r())), unknown, true, 0},
		{"require miss, include unknown", unknownToo(require(r())), no, false, 0},
		{"exclude match", exclude(r()), yes, false, 0},
		{"exclude miss", exclude(r()), no, true, 0},
		{"exclude unknown", exclude(r()), unknown, true, 0},
		{"exclude unknown included", unknownToo(exclude(r())), unknown, false, 0},
		{"weight match", weight(5, r()), yes, true, 5},
		{"negative weight", weight(-5, r()), yes, true, -5},
		{"weight miss", weight(5, r()), no, true, 0},
		{"weight unknown", weight(5, r()), unknown, true, 0},
		{"weight unknown included", unknownToo(weight(5, r())), unknown, true, 5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rules.Evaluate(set(tc.rule), []rules.Job{tc.job}, now)
			if err != nil {
				t.Fatal(err)
			}
			if kept := len(got) == 1; kept != tc.kept {
				t.Fatalf("kept = %v, want %v", kept, tc.kept)
			}
			if tc.kept && got[0].Score != tc.score {
				t.Errorf("score = %d, want %d", got[0].Score, tc.score)
			}
		})
	}
}

func TestBreakdownAndOrder(t *testing.T) {
	job := func(id int64, name string, basis time.Duration) rules.Job {
		return rules.Job{ID: id, Title: name, AgeBasis: now.Add(-basis)}
	}
	s := set(weight(10, title(false, "go")), weight(-3, title(false, "senior")), exclude(title(false, "intern")))
	jobs := []rules.Job{
		job(1, "Rust", day),
		job(2, "Go", 3*day),
		job(3, "Senior Go", day),
		job(4, "Go", 2*day),
		job(5, "Go intern", day),
		job(6, "Go", 2*day),
		{ID: 7, Title: "Go"}, // No age basis sorts after every dated Job.
		job(8, "Senior Rust", 0),
	}
	want := []int64{6, 4, 2, 7, 3, 1, 8}

	for _, order := range []string{"given", "reversed"} {
		got, err := rules.Evaluate(s, jobs, now)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, r := range got {
			ids = append(ids, r.Job.ID)
		}
		if !slices.Equal(ids, want) {
			t.Errorf("%s order: ids = %v, want %v", order, ids, want)
		}
		wantMatches := []rules.Match{
			{Outcome: rules.Matched, Applied: true, Points: 10},
			{Outcome: rules.Matched, Applied: true, Points: -3},
			{Outcome: rules.NotMatched},
		}
		if r := got[4]; r.Score != 7 || !slices.Equal(r.Matches, wantMatches) {
			t.Errorf("%s order: job 3 = %d %v, want 7 %v", order, r.Score, r.Matches, wantMatches)
		}
		slices.Reverse(jobs)
	}
}

func TestEmptyRuleSetKeepsEveryJob(t *testing.T) {
	got, err := rules.Evaluate(set(), []rules.Job{{ID: 1}, {ID: 2}}, now)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v, want both Jobs", got, err)
	}
}

func TestValidate(t *testing.T) {
	good := func() *rulesv1.Rule { return require(age(1)) }
	workMode := rulesv1.CategoryDimension_CATEGORY_DIMENSION_WORK_MODE
	named := func(name string, version int32) *rulesv1.RuleSet {
		return &rulesv1.RuleSet{Name: name, SchemaVersion: version}
	}
	weighted := good()
	weighted.Weight = 2
	noCurrency := require(atLeast(1, ""))
	onlyCurrency := require(listed())
	onlyCurrency.GetSalary().Currency = "EUR"

	bad := map[string]*rulesv1.RuleSet{
		"nil":                   nil,
		"no name":               named(" ", 1),
		"padded name":           named("a ", 1),
		"no version":            named("a", 0),
		"newer version":         named("a", 2),
		"nil rule":              set(nil),
		"no kind":               set(age(1)),
		"unknown kind":          set(&rulesv1.Rule{Kind: 99, Criterion: good().Criterion}),
		"no criterion":          set(&rulesv1.Rule{Kind: rulesv1.RuleKind_RULE_KIND_REQUIRE}),
		"weight rule without":   set(weight(0, age(1))),
		"weight on require":     set(weighted),
		"age zero":              set(require(age(0))),
		"age huge":              set(require(age(1_000_000))),
		"location empty":        set(require(location(&rulesv1.LocationCriterion{}))),
		"location blank":        set(require(location(&rulesv1.LocationCriterion{Texts: []string{" "}}))),
		"title no values":       set(require(title(false))),
		"title blank value":     set(require(title(false, "go", ""))),
		"salary no currency":    set(noCurrency),
		"salary bad currency":   set(require(atLeast(1, "euro"))),
		"salary zero":           set(require(atLeast(0, "EUR"))),
		"salary stray currency": set(onlyCurrency),
		"category no dimension": set(require(category(0, "remote"))),
		"category unknown dim":  set(require(category(99, "remote"))),
		"category no values":    set(require(category(workMode))),
		"category bad value":    set(require(category(workMode, "startup"))),
		"category unknown":      set(require(category(workMode, "unknown"))),
		"flag no match":         set(require(&rulesv1.Rule{Criterion: &rulesv1.Rule_RedFlag{RedFlag: &rulesv1.RedFlagCriterion{}}})),
		"flag no severity":      set(require(severity(0))),
		"flag unknown severity": set(require(severity(99))),
		"flag blank id":         set(require(flagID(" "))),
	}
	for name, s := range bad {
		t.Run(name, func(t *testing.T) {
			if err := rules.Validate(s); err == nil {
				t.Error("Validate = nil, want an error")
			}
			if _, err := rules.Evaluate(s, nil, now); err == nil {
				t.Error("Evaluate = nil error, want an error")
			}
		})
	}
	ok := set(good(), exclude(flagID("x")), weight(-1, atLeast(1, "eur")))
	if err := rules.Validate(proto.CloneOf(ok)); err != nil {
		t.Errorf("Validate(good) = %v", err)
	}
}

func TestRuleName(t *testing.T) {
	named := func(name string) *rulesv1.Rule {
		r := weight(5, listed())
		r.Name = name
		return r
	}
	for _, name := range []string{"", "Pays well", strings.Repeat("a", 100)} {
		if err := rules.Validate(set(named(name))); err != nil {
			t.Errorf("name %q: %v", name, err)
		}
	}
	for _, name := range []string{" ", "padded ", strings.Repeat("a", 101)} {
		if err := rules.Validate(set(named(name))); err == nil {
			t.Errorf("name %q was accepted", name)
		}
	}
	bad := age(0)
	bad.Kind, bad.Name = rulesv1.RuleKind_RULE_KIND_REQUIRE, "Fresh"
	if err := rules.Validate(set(bad)); err == nil || !strings.HasPrefix(err.Error(), `rule 1 ("Fresh"): `) {
		t.Errorf("error = %v, want it to name the Rule", err)
	}
}
