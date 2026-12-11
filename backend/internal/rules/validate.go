package rules

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
)

// SchemaVersion is the version of the Rule Set format that this package reads.
const SchemaVersion = 1

// maxAgeDays is about 100 years. It keeps the age as a time.Duration.
const maxAgeDays = 36500

var currencyCode = regexp.MustCompile(`^[A-Za-z]{3}$`)

var categoryValues = map[rulesv1.CategoryDimension][]string{
	rulesv1.CategoryDimension_CATEGORY_DIMENSION_WORK_MODE: {"onsite", "hybrid", "remote"},
	rulesv1.CategoryDimension_CATEGORY_DIMENSION_MATURITY:  {"startup", "scale-up", "established", "old-school"},
	rulesv1.CategoryDimension_CATEGORY_DIMENSION_EMPLOYMENT_TYPE: {
		"full_time", "part_time", "contract", "temporary", "intern",
	},
}

// The limits keep a Rule Set cheap to evaluate and to cache.
const (
	maxNameLength  = 100
	maxRules       = 50
	maxValues      = 100
	maxValueLength = 200
)

// ValidCategoryValue says whether value is one of the values of a dimension.
func ValidCategoryValue(dimension rulesv1.CategoryDimension, value string) bool {
	return slices.Contains(categoryValues[dimension], value)
}

// Validate says why a Rule Set cannot be saved or evaluated, or returns nil.
func Validate(set *rulesv1.RuleSet) error {
	if name := set.GetName(); name == "" || name != strings.TrimSpace(name) {
		return errors.New("rule set: needs a name without space at its ends")
	}
	if len(set.GetName()) > maxNameLength {
		return fmt.Errorf("rule set: the name is longer than %d bytes", maxNameLength)
	}
	if len(set.GetRules()) > maxRules {
		return fmt.Errorf("rule set: more than %d rules", maxRules)
	}
	if v := set.GetSchemaVersion(); v != SchemaVersion {
		return fmt.Errorf("rule set: schema version %d is not %d", v, SchemaVersion)
	}
	for i, rule := range set.GetRules() {
		if err := validateRule(rule); err != nil {
			if name := rule.GetName(); name != "" {
				return fmt.Errorf("rule %d (%q): %w", i+1, name, err)
			}
			return fmt.Errorf("rule %d: %w", i+1, err)
		}
	}
	return nil
}

func validateRule(rule *rulesv1.Rule) error {
	if name := rule.GetName(); name != strings.TrimSpace(name) || len(name) > maxNameLength {
		return fmt.Errorf("a name has no space at its ends and at most %d bytes", maxNameLength)
	}
	switch rule.GetKind() {
	case rulesv1.RuleKind_RULE_KIND_REQUIRE, rulesv1.RuleKind_RULE_KIND_EXCLUDE:
		if rule.GetWeight() != 0 {
			return errors.New("only a weight rule has a weight")
		}
	case rulesv1.RuleKind_RULE_KIND_WEIGHT:
		if rule.GetWeight() == 0 {
			return errors.New("a weight rule needs a weight")
		}
	default:
		return fmt.Errorf("unknown kind %v", rule.GetKind())
	}

	if err := checkValues(rule); err != nil {
		return err
	}

	switch c := rule.GetCriterion().(type) {
	case *rulesv1.Rule_Age:
		if d := c.Age.GetMaxDays(); d < 1 || d > maxAgeDays {
			return fmt.Errorf("age: max days must be from 1 to %d", maxAgeDays)
		}
	case *rulesv1.Rule_Location:
		l := c.Location
		values := slices.Concat(l.GetCountries(), l.GetCities(), l.GetTexts())
		if len(values) == 0 && !l.GetAllowRemote() {
			return errors.New("location: needs a place, or remote allowed")
		}
		if slices.ContainsFunc(values, blank) {
			return errors.New("location: empty value")
		}
	case *rulesv1.Rule_Title:
		if v := c.Title.GetValues(); len(v) == 0 || slices.ContainsFunc(v, blank) {
			return errors.New("title: needs values, none of them empty")
		}
	case *rulesv1.Rule_Salary:
		s := c.Salary
		switch {
		case s == nil:
			return errors.New("salary: empty")
		case s.MinAmount == nil && s.GetCurrency() != "":
			return errors.New("salary: a currency needs a minimum")
		case s.MinAmount != nil && s.GetMinAmount() < 1:
			return errors.New("salary: the minimum must be positive")
		case s.MinAmount != nil && !currencyCode.MatchString(s.GetCurrency()):
			return errors.New("salary: a minimum needs a three letter currency code")
		}
	case *rulesv1.Rule_Category:
		allowed, ok := categoryValues[c.Category.GetDimension()]
		if !ok {
			return fmt.Errorf("category: unknown dimension %v", c.Category.GetDimension())
		}
		values := c.Category.GetValues()
		if len(values) == 0 {
			return errors.New("category: needs values")
		}
		for _, v := range values {
			if !slices.Contains(allowed, v) {
				return fmt.Errorf("category: unknown value %q", v)
			}
		}
	case *rulesv1.Rule_SimilarToStarred:
		// Written so that a NaN fails.
		if m := c.SimilarToStarred.GetMinSimilarity(); !(m > 0 && m <= 1) {
			return errors.New("similarity: the minimum must be more than 0 and at most 1")
		}
	case *rulesv1.Rule_RedFlag:
		switch m := c.RedFlag.GetMatch().(type) {
		case *rulesv1.RedFlagCriterion_FlagId:
			if blank(m.FlagId) {
				return errors.New("red flag: empty id")
			}
		case *rulesv1.RedFlagCriterion_MinSeverity:
			if _, ok := rulesv1.RedFlagSeverity_name[int32(m.MinSeverity)]; !ok ||
				m.MinSeverity == rulesv1.RedFlagSeverity_RED_FLAG_SEVERITY_UNSPECIFIED {
				return fmt.Errorf("red flag: unknown severity %v", m.MinSeverity)
			}
		default:
			return errors.New("red flag: needs a severity or an id")
		}
	default:
		return errors.New("no criterion")
	}
	return nil
}

// checkValues applies the size limits to every list and text of a criterion.
func checkValues(rule *rulesv1.Rule) error {
	location := rule.GetLocation()
	lists := [][]string{
		location.GetCountries(), location.GetCities(), location.GetTexts(),
		rule.GetTitle().GetValues(), rule.GetCategory().GetValues(), {rule.GetRedFlag().GetFlagId()},
	}
	for _, list := range lists {
		if len(list) > maxValues {
			return fmt.Errorf("more than %d values", maxValues)
		}
		if slices.ContainsFunc(list, func(v string) bool { return len(v) > maxValueLength }) {
			return fmt.Errorf("a value is longer than %d bytes", maxValueLength)
		}
	}
	return nil
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }
