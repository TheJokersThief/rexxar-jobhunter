// Package rules evaluates a Rule Set over Jobs: which Jobs it keeps, their
// Score and their order. It does no input or output.
package rules

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
)

// Job holds the effective values of one Job: the caller applies the user's
// overrides and the precedence between sources first. A zero value means that
// the value is not known, and so does "unknown" for a Category.
type Job struct {
	ID        int64
	Title     string
	Locations []Location
	// WorkMode is "onsite", "hybrid" or "remote".
	WorkMode string
	// Maturity is the maturity of the Job's Company.
	Maturity       string
	EmploymentType string
	SalaryMin      *int64
	SalaryMax      *int64
	SalaryCurrency string
	// SalaryPeriod is "year", or "" for a source that does not say, which is
	// also read as yearly.
	SalaryPeriod string
	AgeBasis     time.Time
	RedFlags     []RedFlag
	// Similarity is the highest cosine similarity to a starred Job, 0 when no
	// Job is starred, and nil when it cannot be told.
	Similarity *float64
}

// Location is one place a Job is offered in.
type Location struct {
	Raw     string
	Country string
	City    string
}

// RedFlag is a Red Flag of a Job.
type RedFlag struct {
	ID       string
	Severity string // "info", "warn" or "high"
	// Dismissed flags match no Rule.
	Dismissed bool
}

// Outcome says whether a Job meets the criterion of a Rule.
type Outcome int

// The outcomes. Unknown means that the Job lacks the data to tell.
const (
	NotMatched Outcome = iota
	Matched
	Unknown
)

// Match is what one Rule found on one Job.
type Match struct {
	Outcome Outcome
	// Applied says that the Rule counted the Job as a match: the outcome is
	// Matched, or it is Unknown and the Rule includes unknown values.
	Applied bool
	// Points is what the Rule added to the Score.
	Points int
}

// Result is a Job that a Rule Set keeps.
type Result struct {
	Job   Job
	Score int
	// Matches has one entry for each Rule, in the order of the Rule Set.
	Matches []Match
}

// Evaluate returns the Jobs that the Rule Set keeps, by Score descending, then
// newest age basis, then highest id. now is the time that ages count from. It
// returns an error when Validate rejects the Rule Set.
func Evaluate(set *rulesv1.RuleSet, jobs []Job, now time.Time) ([]Result, error) {
	return run(set, jobs, now, false)
}

// ScoreAll is Evaluate, but it also keeps the Jobs that a require or exclude
// Rule would drop.
func ScoreAll(set *rulesv1.RuleSet, jobs []Job, now time.Time) ([]Result, error) {
	return run(set, jobs, now, true)
}

func run(set *rulesv1.RuleSet, jobs []Job, now time.Time, all bool) ([]Result, error) {
	if err := Validate(set); err != nil {
		return nil, err
	}
	var out []Result
	for _, job := range jobs {
		if r, kept := evaluate(set.GetRules(), job, now); kept || all {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b Result) int {
		return cmp.Or(
			cmp.Compare(b.Score, a.Score),
			b.Job.AgeBasis.Compare(a.Job.AgeBasis),
			cmp.Compare(b.Job.ID, a.Job.ID),
		)
	})
	return out, nil
}

func evaluate(list []*rulesv1.Rule, job Job, now time.Time) (Result, bool) {
	res := Result{Job: job, Matches: make([]Match, len(list))}
	kept := true
	for i, rule := range list {
		m := Match{Outcome: outcome(rule, job, now)}
		m.Applied = m.Outcome == Matched || (m.Outcome == Unknown && rule.GetIncludeUnknown())
		switch rule.GetKind() {
		case rulesv1.RuleKind_RULE_KIND_REQUIRE:
			kept = kept && m.Applied
		case rulesv1.RuleKind_RULE_KIND_EXCLUDE:
			kept = kept && !m.Applied
		case rulesv1.RuleKind_RULE_KIND_WEIGHT:
			if m.Applied {
				m.Points = int(rule.GetWeight())
				res.Score += m.Points
			}
		}
		res.Matches[i] = m
	}
	return res, kept
}

// Validate has already rejected a Rule without a known criterion.
func outcome(rule *rulesv1.Rule, job Job, now time.Time) Outcome {
	switch c := rule.GetCriterion().(type) {
	case *rulesv1.Rule_Age:
		if job.AgeBasis.IsZero() {
			return Unknown
		}
		return is(now.Sub(job.AgeBasis) <= time.Duration(c.Age.GetMaxDays())*24*time.Hour)
	case *rulesv1.Rule_Location:
		return location(c.Location, job)
	case *rulesv1.Rule_Title:
		if job.Title == "" {
			return Unknown
		}
		found := slices.ContainsFunc(c.Title.GetValues(), func(v string) bool { return contains(job.Title, v) })
		return is(found != c.Title.GetNotContains())
	case *rulesv1.Rule_Salary:
		return salary(c.Salary, job)
	case *rulesv1.Rule_Category:
		var have string
		switch c.Category.GetDimension() {
		case rulesv1.CategoryDimension_CATEGORY_DIMENSION_WORK_MODE:
			have = job.WorkMode
		case rulesv1.CategoryDimension_CATEGORY_DIMENSION_MATURITY:
			have = job.Maturity
		case rulesv1.CategoryDimension_CATEGORY_DIMENSION_EMPLOYMENT_TYPE:
			have = job.EmploymentType
		}
		if have == "" || have == "unknown" {
			return Unknown
		}
		return is(slices.Contains(c.Category.GetValues(), have))
	case *rulesv1.Rule_SimilarToStarred:
		if job.Similarity == nil {
			return Unknown
		}
		return is(*job.Similarity >= c.SimilarToStarred.GetMinSimilarity())
	case *rulesv1.Rule_RedFlag:
		return is(slices.ContainsFunc(job.RedFlags, func(f RedFlag) bool {
			if f.Dismissed {
				return false
			}
			if id := c.RedFlag.GetFlagId(); id != "" {
				return f.ID == id
			}
			return severities[f.Severity] >= c.RedFlag.GetMinSeverity()
		}))
	}
	return Unknown
}

var severities = map[string]rulesv1.RedFlagSeverity{
	"info": rulesv1.RedFlagSeverity_RED_FLAG_SEVERITY_INFO,
	"warn": rulesv1.RedFlagSeverity_RED_FLAG_SEVERITY_WARN,
	"high": rulesv1.RedFlagSeverity_RED_FLAG_SEVERITY_HIGH,
}

func is(b bool) Outcome {
	if b {
		return Matched
	}
	return NotMatched
}

func contains(text, part string) bool {
	return strings.Contains(fold(text), fold(part))
}

// fold removes case. Lower case alone keeps letters with two lower forms apart,
// such as the two Greek sigmas.
func fold(s string) string {
	return strings.Map(func(r rune) rune { return unicode.ToLower(unicode.ToUpper(r)) }, s)
}

// location matches when any entry of the criterion is met. It is Unknown when
// none is, but a missing value could have met one.
func location(c *rulesv1.LocationCriterion, job Job) Outcome {
	unknown := false
	if c.GetAllowRemote() {
		switch job.WorkMode {
		case "remote":
			return Matched
		case "", "unknown":
			unknown = true
		}
	}
	countries, cities, texts := c.GetCountries(), c.GetCities(), c.GetTexts()
	if len(countries)+len(cities)+len(texts) > 0 && len(job.Locations) == 0 {
		unknown = true
	}
	for _, l := range job.Locations {
		if equalsAny(l.Country, countries) || equalsAny(l.City, cities) ||
			slices.ContainsFunc(texts, func(v string) bool { return contains(l.Raw, v) }) {
			return Matched
		}
		if (l.Country == "" && len(countries) > 0) || (l.City == "" && len(cities) > 0) {
			unknown = true
		}
	}
	if unknown {
		return Unknown
	}
	return NotMatched
}

func equalsAny(have string, want []string) bool {
	have = strings.TrimSpace(have)
	return have != "" && slices.ContainsFunc(want, func(v string) bool {
		return strings.EqualFold(have, strings.TrimSpace(v))
	})
}

// salary converts no currency or period, so an amount that cannot be compared
// is Unknown.
func salary(c *rulesv1.SalaryCriterion, job Job) Outcome {
	listed := job.SalaryMin != nil || job.SalaryMax != nil
	if c.MinAmount == nil {
		return is(listed)
	}
	if !listed || !strings.EqualFold(job.SalaryCurrency, c.GetCurrency()) ||
		(job.SalaryPeriod != "" && job.SalaryPeriod != "year") {
		return Unknown
	}
	if job.SalaryMax != nil {
		return is(*job.SalaryMax >= c.GetMinAmount())
	}
	// Without a top, a lower bound under the amount says nothing.
	if *job.SalaryMin >= c.GetMinAmount() {
		return Matched
	}
	return Unknown
}
