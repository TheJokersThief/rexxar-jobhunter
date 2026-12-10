// Package categorise applies the keyword rules for work mode and Red Flags. The
// word lists are YAML files in the binary.
package categorise

import (
	"bytes"
	_ "embed" // Embeds the word lists.
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

var (
	//go:embed workmode.yaml
	workModeYAML []byte
	//go:embed redflags.yaml
	redFlagsYAML []byte

	shipped = mustLoad()
)

// contextRunes is how much text evidence keeps on each side of a match.
const contextRunes = 40

// Rules are the compiled word lists.
type Rules struct {
	ignore []*regexp.Regexp
	modes  []mode
	flags  []flag
}

type mode struct {
	name     string
	matchers []*regexp.Regexp
	// header matchers read the title and the locations only.
	header []*regexp.Regexp
}

type flag struct {
	store.RedFlag
	matchers     []*regexp.Regexp
	unless       *regexp.Regexp
	unlessSalary bool
}

type matcherList struct {
	Phrases  []string `yaml:"phrases"`
	Patterns []string `yaml:"patterns"`
}

// Lists returns the shipped work mode and Red Flag lists.
func Lists() (workMode, redFlags []byte) {
	return slices.Clone(workModeYAML), slices.Clone(redFlagsYAML)
}

// WorkMode returns the work mode that the shipped rules read from a Job, or ""
// when they find none.
func WorkMode(title string, locations []string, description string) string {
	return shipped.WorkMode(title, locations, description)
}

// RedFlags returns the Red Flags that the shipped rules raise on a Job.
// hasSalary says that the board gave a salary range.
func RedFlags(title, description string, hasSalary bool) []store.RedFlag {
	return shipped.RedFlags(title, description, hasSalary)
}

// WorkMode is the method form of the package function.
func (r *Rules) WorkMode(title string, locations []string, description string) string {
	header := r.strip(strings.Join(append([]string{title}, locations...), "\n"))
	body := r.strip(description)
	// The list is in order of precedence.
	for _, m := range r.modes {
		matches := func(text string) func(*regexp.Regexp) bool {
			return func(re *regexp.Regexp) bool { return re.MatchString(text) }
		}
		if slices.ContainsFunc(m.header, matches(header)) ||
			slices.ContainsFunc(m.matchers, matches(header)) ||
			slices.ContainsFunc(m.matchers, matches(body)) {
			return m.name
		}
	}
	return ""
}

// strip removes the text that says nothing about the work mode.
func (r *Rules) strip(text string) string {
	text = clean(text)
	// The mark keeps the words on each side from joining into a phrase.
	for _, re := range r.ignore {
		text = re.ReplaceAllString(text, "|")
	}
	return text
}

// RedFlags is the method form of the package function.
func (r *Rules) RedFlags(title, description string, hasSalary bool) []store.RedFlag {
	texts := []string{clean(title), clean(description)}
	var out []store.RedFlag
	for _, f := range r.flags {
		if f.unlessSalary && hasSalary {
			continue
		}
		if f.unless != nil && slices.ContainsFunc(texts, f.unless.MatchString) {
			continue
		}
		for _, text := range texts {
			if at := first(text, f.matchers); at != nil {
				found := f.RedFlag
				found.Evidence = evidence(text, at[0], at[1])
				out = append(out, found)
				break
			}
		}
	}
	return out
}

// Boards write apostrophes in both forms.
func clean(s string) string { return strings.ReplaceAll(s, "’", "'") }

// A text such as "no long hours" denies the flag.
var negation = regexp.MustCompile(`(?i)\b(?:no|not|never|without)[\s\p{Zs}]+(?:(?:a|an|any|expected)[\s\p{Zs}]+)?$`)

// first returns the position of the earliest match that is not negated, or nil.
func first(text string, matchers []*regexp.Regexp) []int {
	var best []int
	for _, re := range matchers {
		for _, at := range re.FindAllStringIndex(text, -1) {
			if negation.MatchString(text[:at[0]]) {
				continue
			}
			if best == nil || at[0] < best[0] {
				best = at
			}
			break
		}
	}
	return best
}

// evidence is the match with a little text on each side, on one line. It is cut
// between words.
func evidence(text string, from, to int) string {
	start, end := from, to
	for range contextRunes {
		if from > 0 {
			_, n := utf8.DecodeLastRuneInString(text[:from])
			from -= n
		}
		if to < len(text) {
			_, n := utf8.DecodeRuneInString(text[to:])
			to += n
		}
	}
	// A side that stops inside a word loses that part of the word.
	if before, _ := utf8.DecodeLastRuneInString(text[:from]); from > 0 && !unicode.IsSpace(before) {
		if i := strings.IndexFunc(text[from:start], unicode.IsSpace); i >= 0 {
			from += i
		}
	}
	if after, _ := utf8.DecodeRuneInString(text[to:]); to < len(text) && !unicode.IsSpace(after) {
		if i := strings.LastIndexFunc(text[end:to], unicode.IsSpace); i >= 0 {
			to = end + i
		}
	}
	return strings.Join(strings.Fields(text[from:to]), " ")
}

// Load compiles and validates the two lists.
func Load(workMode, redFlags []byte) (*Rules, error) {
	var wm struct {
		Ignore       matcherList `yaml:"ignore"`
		HybridHeader matcherList `yaml:"hybrid_header"`
		Hybrid       matcherList `yaml:"hybrid"`
		Remote       matcherList `yaml:"remote"`
		Onsite       matcherList `yaml:"onsite"`
	}
	if err := decode(workMode, &wm); err != nil {
		return nil, fmt.Errorf("work mode list: %w", err)
	}
	ignore, err := compile(wm.Ignore)
	if err != nil {
		return nil, fmt.Errorf("work mode ignore: %w", err)
	}
	r := &Rules{ignore: ignore}
	for _, m := range []struct {
		name string
		list matcherList
	}{{"hybrid", wm.Hybrid}, {"remote", wm.Remote}, {"onsite", wm.Onsite}} {
		matchers, err := compile(m.list)
		if err != nil {
			return nil, fmt.Errorf("work mode %s: %w", m.name, err)
		}
		r.modes = append(r.modes, mode{name: m.name, matchers: matchers})
	}
	// Hybrid is the first mode.
	if r.modes[0].header, err = compile(wm.HybridHeader); err != nil {
		return nil, fmt.Errorf("work mode hybrid_header: %w", err)
	}

	var rf struct {
		Flags []struct {
			ID           string `yaml:"id"`
			Reason       string `yaml:"reason"`
			Severity     string `yaml:"severity"`
			matcherList  `yaml:",inline"`
			Unless       string `yaml:"unless"`
			UnlessSalary bool   `yaml:"unless_salary"`
		} `yaml:"flags"`
	}
	if err := decode(redFlags, &rf); err != nil {
		return nil, fmt.Errorf("red flag list: %w", err)
	}
	if len(rf.Flags) == 0 {
		return nil, errors.New("red flag list: no flags")
	}
	seen := map[string]bool{}
	for _, src := range rf.Flags {
		if src.ID == "" || src.Reason == "" || seen[src.ID] {
			return nil, fmt.Errorf("red flag %q: needs a unique id and a reason", src.ID)
		}
		seen[src.ID] = true
		if !slices.Contains([]string{"info", "warn", "high"}, src.Severity) {
			return nil, fmt.Errorf("red flag %s: unknown severity %q", src.ID, src.Severity)
		}
		f := flag{
			RedFlag:      store.RedFlag{ID: src.ID, Severity: src.Severity, Reason: src.Reason},
			unlessSalary: src.UnlessSalary,
		}
		var err error
		if f.matchers, err = compile(src.matcherList); err != nil {
			return nil, fmt.Errorf("red flag %s: %w", src.ID, err)
		}
		if src.Unless != "" {
			if f.unless, err = regexp.Compile("(?i)" + src.Unless); err != nil {
				return nil, fmt.Errorf("red flag %s: %w", src.ID, err)
			}
		}
		r.flags = append(r.flags, f)
	}
	return r, nil
}

// A misspelled key must fail, not be ignored.
func decode(data []byte, into any) error {
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	return d.Decode(into)
}

var edges = regexp.MustCompile(`^[a-zA-Z0-9](?:.*[a-zA-Z0-9])?$`)

func compile(list matcherList) ([]*regexp.Regexp, error) {
	var exprs []string
	for _, p := range list.Phrases {
		// A word boundary needs a letter or digit at each end.
		if !edges.MatchString(p) {
			return nil, fmt.Errorf("phrase %q must start and end with a letter or digit", p)
		}
		words := strings.Fields(p)
		for i := range words {
			words[i] = regexp.QuoteMeta(words[i])
		}
		// \s does not include the non-breaking space.
		exprs = append(exprs, `\b`+strings.Join(words, `[\s\p{Zs}]+`)+`\b`)
	}
	exprs = append(exprs, list.Patterns...)
	if len(exprs) == 0 {
		return nil, errors.New("no phrases or patterns")
	}
	out := make([]*regexp.Regexp, len(exprs))
	for i, e := range exprs {
		re, err := regexp.Compile("(?i)" + e)
		if err != nil {
			return nil, err
		}
		if re.MatchString("") {
			return nil, fmt.Errorf("pattern %q matches empty text", e)
		}
		out[i] = re
	}
	return out, nil
}

func mustLoad() *Rules {
	r, err := Load(workModeYAML, redFlagsYAML)
	if err != nil {
		panic(err)
	}
	return r
}
