package ats

import (
	"bytes"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/useragent"
)

// The rules of robots.txt that are for this app.
// https://www.rfc-editor.org/rfc/rfc9309
type robotsRules struct {
	rules []robotsRule
	// delay is what the site asks for. The caller sets the limit.
	delay time.Duration
}

// Rules after this size are ignored, which RFC 9309 permits. It limits the work
// for each path of a large sitemap.
const robotsMaxBytes = 500 << 10

type robotsRule struct {
	pattern string
	allow   bool
}

// parseRobots keeps the groups that name this app, or the "*" groups if no
// group names it.
func parseRobots(data []byte) robotsRules {
	var own, all robotsRules
	var named, forOwn, forAll, inAgents bool
	if len(data) > robotsMaxBytes {
		// A cut rule would refuse more than the site asks, so it goes too.
		data = data[:max(bytes.LastIndexAny(data[:robotsMaxBytes], "\r\n"), 0)]
	}
	text := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line, _, _ = strings.Cut(line, "#")
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if key == "user-agent" {
			if !inAgents {
				forOwn, forAll, inAgents = false, false, true
			}
			token, _, _ := strings.Cut(value, "/")
			switch {
			case value == "*":
				forAll = true
			case strings.EqualFold(token, useragent.Value):
				forOwn, named = true, true
			}
			continue
		}
		var add func(*robotsRules)
		switch key {
		case "allow", "disallow":
			add = func(r *robotsRules) {
				if value != "" {
					pattern := escapeRobotsPath(value)
					// "**" means the same as "*" and costs more to match.
					for strings.Contains(pattern, "**") {
						pattern = strings.ReplaceAll(pattern, "**", "*")
					}
					r.rules = append(r.rules, robotsRule{pattern, key == "allow"})
				}
			}
		case "crawl-delay":
			add = func(r *robotsRules) {
				seconds, err := strconv.ParseFloat(value, 64)
				if err == nil && seconds > 0 {
					// A day is enough, and a larger number can overflow.
					r.delay = time.Duration(math.Min(seconds, 86400) * float64(time.Second))
				}
			}
		default:
			continue
		}
		inAgents = false
		if forOwn {
			add(&own)
		}
		if forAll {
			add(&all)
		}
	}
	if named {
		return own
	}
	return all
}

// allowed says that the rules permit a request for path, which can have a
// query. The longest rule that matches wins, and a tie goes to Allow.
func (r robotsRules) allowed(path string) bool {
	path = escapeRobotsPath(path)
	longest, allow := -1, true
	for _, rule := range r.rules {
		n := len(rule.pattern)
		if (n > longest || n == longest && rule.allow) && robotsMatch(rule.pattern, path) {
			longest, allow = n, rule.allow
		}
	}
	return allow
}

// robotsMatch matches a rule with "*" and a final "$". It takes the first place
// of each part, so it never goes back.
func robotsMatch(pattern, path string) bool {
	pattern, anchored := strings.CutSuffix(pattern, "$")
	part, pattern, wild := strings.Cut(pattern, "*")
	rest, found := strings.CutPrefix(path, part)
	if !found {
		return false
	}
	if !wild {
		return !anchored || rest == ""
	}
	for {
		part, pattern, wild = strings.Cut(pattern, "*")
		if !wild {
			break
		}
		if _, rest, found = strings.Cut(rest, part); !found {
			return false
		}
	}
	if anchored {
		return strings.HasSuffix(rest, part)
	}
	return strings.Contains(rest, part)
}

// escapeRobotsPath gives rules and paths one spelling: an unreserved character
// is plain, and a byte that is not ASCII is percent-encoded in upper case.
func escapeRobotsPath(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '%' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				i += 2
				if d := byte(v); unreserved(d) {
					b.WriteByte(d)
				} else {
					b.Write([]byte{'%', hexDigits[d>>4], hexDigits[d&15]})
				}
				continue
			}
		}
		if c >= 0x80 {
			b.Write([]byte{'%', hexDigits[c>>4], hexDigits[c&15]})
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func unreserved(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
		c == '-' || c == '.' || c == '_' || c == '~'
}
