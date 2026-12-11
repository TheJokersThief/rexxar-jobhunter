package normalize

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// htmlText marks what it finds in the HTML with these control characters, and
// reads them again line by line. marker is on both sides of a list marker.
const (
	marker     = "\x01"
	headingOn  = "\x02"
	headingOff = "\x03"
	boldOn     = "\x04"
	boldOff    = "\x05"
	blockEnd   = "\x06"
)

// A longer bold line is emphasis, not a heading.
const maxHeadingRunes = 100

var dropMarks = strings.NewReplacer(marker, "", headingOn, "", headingOff, "", boldOn, "", boldOff, "", blockEnd, "")

// A shorter line was ended on purpose, as in a list written with <br>.
const minWrappedRunes = 40

var numericEntity = regexp.MustCompile(`&#(?:[xX][0-9a-fA-F]+|[0-9]+);?`)

// htmlText turns HTML into text with one line for each block. plain holds the
// text alone, for everything that reads or compares it. markup has the same
// lines, and starts a heading with "## ", a bullet with "- " and a numbered
// item with its number, such as "1. ". It is for display.
func htmlText(content string) (plain, markup string) {
	s := hidden.ReplaceAllString(dropMarks.Replace(content), "")
	// One entry for each open list: the number of the last item, or -1 in a
	// list without numbers.
	var lists []int
	s = tag.ReplaceAllStringFunc(s, func(t string) string {
		name := strings.ToLower(tagName.FindString(t))
		switch name {
		case "<b", "<strong":
			return boldOn
		case "</b", "</strong":
			return boldOff
		}
		if !blockTag.MatchString(t) {
			return ""
		}
		switch name {
		// A heading never holds a list, so one that is not closed ends here.
		case "<ul":
			lists = append(lists, -1)
			return headingOff + "\n"
		case "<ol":
			lists = append(lists, 0)
			return headingOff + "\n"
		case "</ul", "</ol":
			lists = lists[:max(0, len(lists)-1)]
		case "<li":
			item := "- "
			if i := len(lists) - 1; i >= 0 && lists[i] >= 0 {
				lists[i]++
				item = strconv.Itoa(lists[i]) + ". "
			}
			return "\n" + marker + item + marker
		case "</li":
			return blockEnd + "\n" + marker + marker
		case "<h1", "<h2", "<h3", "<h4", "<h5", "<h6":
			return "\n" + headingOn
		case "</h1", "</h2", "</h3", "</h4", "</h5", "</h6":
			return headingOff + blockEnd + "\n"
		}
		if strings.HasPrefix(name, "</") {
			return blockEnd + "\n"
		}
		return "\n"
	})

	// An entity must not write one of the control characters.
	s = numericEntity.ReplaceAllStringFunc(s, func(e string) string {
		if dropMarks.Replace(html.UnescapeString(e)) == "" {
			return ""
		}
		return e
	})

	var texts, marked strings.Builder
	// previous is the last line of text, or "" after a heading.
	var previous, item string
	var heading bool
	var bold int
	// Entities in the text itself were escaped twice. Unescaping them only now
	// keeps a literal "<" from being read as a tag.
	for line := range strings.SplitSeq(html.UnescapeString(s), "\n") {
		// A marker waits for the first text, which can be in a later line.
		if before, rest, ok := strings.Cut(line, marker); ok {
			if next, after, ok := strings.Cut(rest, marker); ok {
				item, line = next, before+after
			}
		}
		inHeading := heading || strings.Contains(line, headingOn)
		if on, off := strings.LastIndex(line, headingOn), strings.LastIndex(line, headingOff); on != off {
			heading = on > off
		}
		allBold := boldOnly(line, &bold)
		text := strings.TrimSpace(dropMarks.Replace(line))
		if text == "" {
			continue
		}
		// A long line under a heading that was not closed is not part of it.
		if inHeading && !strings.Contains(line, headingOn) && utf8.RuneCountInString(text) > maxHeadingRunes {
			inHeading, heading = false, false
		}
		isTitle := inHeading || item == "" && allBold && isHeading(text)
		separator, prefix := "\n", item
		switch {
		case isTitle:
			prefix = "## "
		case item != "":
		case wraps(previous, text):
			separator = " "
			if brokenWord(previous) {
				separator = ""
			}
		case strings.HasPrefix(text, "## "):
			// It looks the same, and is not read as the mark of a heading.
			text = "##\u00a0" + text[3:]
		}
		if texts.Len() > 0 {
			texts.WriteString(separator)
			marked.WriteString(separator)
		}
		texts.WriteString(text)
		marked.WriteString(prefix + text)
		previous, item = text, ""
		if isTitle {
			previous = ""
		}
	}
	return texts.String(), marked.String()
}

// wraps says that next goes on with the sentence of previous. Some postings
// end each line of a paragraph with <br> or with its own block.
func wraps(previous, next string) bool {
	if utf8.RuneCountInString(previous) < minWrappedRunes {
		return false
	}
	if end, _ := utf8.DecodeLastRuneInString(strings.TrimRight(previous, `"'”’)`)); strings.ContainsRune(".!?:;。", end) {
		return false
	}
	first, _ := utf8.DecodeRuneInString(next)
	return unicode.IsLower(first)
}

// brokenWord says that the line ends inside a word with a hyphen, as in "real-".
func brokenWord(line string) bool {
	start, ok := strings.CutSuffix(line, "-")
	last, _ := utf8.DecodeLastRuneInString(start)
	return ok && unicode.IsLetter(last)
}

// boldOnly says that all text of the line is bold, apart from a colon. depth
// is the number of open bold tags, and carries over to the next line.
func boldOnly(line string, depth *int) bool {
	found, other := false, false
	for _, r := range line {
		switch string(r) {
		case boldOn:
			*depth++
		case boldOff:
			*depth = max(0, *depth-1)
		case blockEnd:
			// A bold tag that is not closed ends with its block.
			*depth = 0
		case marker, headingOn, headingOff:
		default:
			if unicode.IsSpace(r) || r == ':' {
				continue
			}
			if *depth > 0 {
				found = true
			} else {
				other = true
			}
		}
	}
	return found && !other
}

func isHeading(text string) bool {
	return utf8.RuneCountInString(text) <= maxHeadingRunes && !strings.HasSuffix(text, ".") && !strings.HasSuffix(text, "!")
}
