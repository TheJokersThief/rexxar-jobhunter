package ats

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// jobPosting is the detail of one job page. The field order is part of the
// format.
type jobPosting struct {
	Title          string        `json:"title"`
	Description    string        `json:"description"`
	DatePosted     string        `json:"datePosted"`
	EmploymentType string        `json:"employmentType"`
	Department     string        `json:"department"`
	Remote         bool          `json:"remote"`
	Locations      []jobLocation `json:"locations"`
}

type jobLocation struct {
	City    string `json:"city"`
	Region  string `json:"region"`
	Country string `json:"country"`
}

// ParseJobPage reads the schema.org JobPosting that a job page publishes for
// search engines, as JSON-LD or as microdata. It follows no URL of the page.
// https://schema.org/JobPosting
func ParseJobPage(page []byte) ([]byte, error) {
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, fmt.Errorf("%w: parse job page: %w", ErrIncomplete, err)
	}
	posting, ok := jsonLDPosting(doc)
	if !ok {
		posting, ok = microdataPosting(doc)
	}
	if !ok {
		return nil, fmt.Errorf("%w: no job posting with a title", ErrIncomplete)
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(posting); err != nil {
		return nil, fmt.Errorf("ats: encode job posting: %w", err)
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

func jsonLDPosting(doc *html.Node) (jobPosting, bool) {
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "script" || n.FirstChild == nil ||
			!strings.EqualFold(strings.TrimSpace(attr(n, "type")), "application/ld+json") {
			continue
		}
		// Real pages have raw control characters in strings, which JSON
		// does not permit.
		data := []byte(n.FirstChild.Data)
		for i, c := range data {
			if c < ' ' {
				data[i] = ' '
			}
		}
		var value any
		if json.Unmarshal(data, &value) != nil {
			continue
		}
		if p, ok := findPosting(value); ok {
			// Some sites escape the HTML of the description one time more.
			if !strings.Contains(p.Description, "<") && strings.Contains(p.Description, "&lt;") {
				p.Description = html.UnescapeString(p.Description)
			}
			return p, true
		}
	}
	return jobPosting{}, false
}

// findPosting looks in a value, in its arrays and in its "@graph".
func findPosting(value any) (jobPosting, bool) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if p, ok := findPosting(item); ok {
				return p, true
			}
		}
	case map[string]any:
		if slices.Contains(list(v["@type"]), any("JobPosting")) {
			if p := newPosting(v); p.Title != "" {
				return p, true
			}
		}
		return findPosting(v["@graph"])
	}
	return jobPosting{}, false
}

// newPosting reads the properties of one JobPosting, from JSON-LD or from
// microdata.
func newPosting(m map[string]any) jobPosting {
	description, _ := m["description"].(string)
	p := jobPosting{
		Title:          plainText(m["title"]),
		Description:    strings.TrimSpace(description),
		DatePosted:     plainText(m["datePosted"]),
		EmploymentType: joinText(m["employmentType"]),
		Department:     plainText(m["occupationalCategory"]),
		Remote:         slices.Contains(strings.Fields(joinText(m["jobLocationType"])), "TELECOMMUTE"),
		Locations:      []jobLocation{},
	}
	for _, item := range list(m["jobLocation"]) {
		place, _ := item.(map[string]any)
		address, _ := place["address"].(map[string]any)
		country := address["addressCountry"]
		if named, ok := country.(map[string]any); ok {
			country = named["name"]
		}
		location := jobLocation{
			City:    plainText(address["addressLocality"]),
			Region:  plainText(address["addressRegion"]),
			Country: plainText(country),
		}
		// Some sites put the whole place in the street. With any other part,
		// the street is a real street and not a location.
		if location == (jobLocation{}) {
			location.City = plainText(address["streetAddress"])
		}
		if location != (jobLocation{}) {
			p.Locations = append(p.Locations, location)
		}
	}
	return p
}

// list makes one value and an array of values the same.
func list(value any) []any {
	switch v := value.(type) {
	case nil:
		return nil
	case []any:
		return v
	}
	return []any{value}
}

func plainText(value any) string {
	s, _ := value.(string)
	return strings.TrimSpace(html.UnescapeString(s))
}

func joinText(value any) string {
	var out []string
	for _, item := range list(value) {
		if s := plainText(item); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " ")
}

func microdataPosting(doc *html.Node) (jobPosting, bool) {
	// Items and properties can nest, so a hostile page could make the server
	// read the same text many times. The budget is a few readings of the page.
	m := microdata{budget: 1 << 16}
	for n := range doc.Descendants() {
		m.budget += 4 * size(n)
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || !isPostingType(attr(n, "itemtype")) {
			continue
		}
		item := map[string]any{}
		m.readItem(n, item)
		if m.budget < 0 {
			break
		}
		if p := newPosting(item); p.Title != "" {
			return p, true
		}
	}
	return jobPosting{}, false
}

// The properties that newPosting reads.
var postingProperties = []string{
	"title", "description", "datePosted", "employmentType", "occupationalCategory", "jobLocationType",
	"jobLocation", "address", "addressLocality", "addressRegion", "addressCountry", "streetAddress", "name",
}

type microdata struct{ budget int }

// size is about the number of bytes of a node in the page.
func size(n *html.Node) int {
	total := 1 + len(n.Data)
	for _, a := range n.Attr {
		total += len(a.Key) + len(a.Val)
	}
	return total
}

// spendBelow pays for one reading of the nodes below n.
func (m *microdata) spendBelow(n *html.Node) bool {
	for c := range n.Descendants() {
		if m.budget -= size(c); m.budget < 0 {
			return false
		}
	}
	return m.budget >= 0
}

func isPostingType(itemtype string) bool {
	return slices.ContainsFunc(strings.Fields(itemtype), func(s string) bool {
		return strings.HasSuffix(s, "://schema.org/JobPosting")
	})
}

// readItem puts the microdata properties below n into item. The properties of a
// nested item belong to that item. The first value of a name wins, except for
// jobLocation, which can repeat.
func (m *microdata) readItem(n *html.Node, item map[string]any) {
	for c := range n.ChildNodes() {
		if m.budget -= size(c); m.budget < 0 {
			return
		}
		if c.Type != html.ElementNode {
			continue
		}
		// An element can repeat a name any number of times.
		var names []string
		for _, name := range strings.Fields(attr(c, "itemprop")) {
			if slices.Contains(postingProperties, name) && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		nested := hasAttr(c, "itemscope")
		if len(names) > 0 {
			var value any
			if nested {
				child := map[string]any{}
				m.readItem(c, child)
				value = child
			}
			for _, name := range names {
				if _, seen := item[name]; seen && name != "jobLocation" {
					continue
				}
				if !nested {
					value = m.propertyValue(c, name)
				}
				if name == "jobLocation" {
					item[name] = append(list(item[name]), value)
				} else {
					item[name] = value
				}
			}
		}
		if !nested {
			m.readItem(c, item)
		}
	}
}

func (m *microdata) propertyValue(n *html.Node, name string) string {
	if hasAttr(n, "content") {
		return attr(n, "content")
	}
	if hasAttr(n, "datetime") {
		return attr(n, "datetime")
	}
	if !m.spendBelow(n) {
		return ""
	}
	var b strings.Builder
	if name == "description" {
		for c := range n.ChildNodes() {
			// A write to a strings.Builder does not fail, and the parser
			// makes no tree that Render refuses.
			if err := html.Render(&b, c); err != nil {
				return ""
			}
		}
		return b.String()
	}
	for c := range n.Descendants() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	// The parser already decoded the entities, and newPosting decodes once more.
	return html.EscapeString(strings.Join(strings.Fields(b.String()), " "))
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasAttr(n *html.Node, key string) bool {
	return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key })
}
