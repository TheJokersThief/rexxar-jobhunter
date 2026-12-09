package normalize_test

import (
	"encoding/json"
	"html"
	"reflect"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func parse(t *testing.T, snapshot, detail string) store.NormalizedJob {
	t.Helper()
	var d []byte
	if detail != "" {
		d = []byte(detail)
	}
	n, err := normalize.Greenhouse([]byte(snapshot), d)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestGreenhouseDescription(t *testing.T) {
	tests := []struct{ name, html, want string }{
		{"escaped input", "<p>Hello <b>wor</b>ld</p><p>Bye<br/>now</p>", "Hello world\nBye\nnow"},
		{"script and style", "<style>p{}</style><p>a</p><SCRIPT type=\"x\">var s = '<p>no</p>';</SCRIPT><p>b</p>", "a\nb"},
		{"nested list", "<ul>\n  <li>one\n    <ul><li>two</li></ul>\n  </li>\n\n\n  <li>three</li>\n</ul>", "one\ntwo\nthree"},
		{"entities", "<p>R&amp;D &lt;fast&gt;&nbsp;&mdash; it&#39;s</p>", "R&D <fast> — it's"},
		{"quoted bracket", `<a title="a>b" href="/x">link</a> if 1 &lt; 2`, "link if 1 < 2"},
		{"comment", "a<!-- <p>hidden</p> -->b", "ab"},
		{"unclosed script", "<p>a</p><script>var x = 1;", "a"},
		{"unclosed comment", "a<!-- <p>hidden</p>", "a"},
		{"apostrophe in unquoted value", "<div data-x=don't>Keep</div><p>we're hiring</p>", "Keep\nwe're hiring"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Greenhouse sends the HTML entity-escaped.
			raw, err := json.Marshal(map[string]string{"content": html.EscapeString(tt.html)})
			if err != nil {
				t.Fatal(err)
			}
			if got := parse(t, string(raw), "").Description; got != tt.want {
				t.Errorf("description = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGreenhouseFields(t *testing.T) {
	got := parse(t, `{"title":"Engineer","departments":[{"name":"R&D"},{"name":"Other"}],
		"updated_at":"2026-02-03T04:05:06-05:00"}`, `{"first_published":"2026-01-02T00:00:00Z"}`)
	if got.Title != "Engineer" || got.Department != "R&D" || got.Team != "" || got.EmploymentType != "unknown" {
		t.Errorf("fields = %+v", got)
	}
	if got.BoardUpdatedAt == nil || !got.BoardUpdatedAt.Equal(time.Date(2026, 2, 3, 9, 5, 6, 0, time.UTC)) {
		t.Errorf("updated = %v", got.BoardUpdatedAt)
	}
	if got.BoardCreatedAt == nil || !got.BoardCreatedAt.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("created = %v", got.BoardCreatedAt)
	}
	empty := parse(t, `{}`, "")
	if empty.Department != "" || empty.BoardCreatedAt != nil || empty.BoardUpdatedAt != nil || empty.Locations != nil {
		t.Errorf("empty = %+v", empty)
	}
}

func TestGreenhouseLocations(t *testing.T) {
	got := parse(t, `{"location":{"name":" Austin, TX, USA ; Dublin, Leinster| Remote ;; a,b,c,d "}}`, "").Locations
	want := []store.Location{
		{Raw: "Austin, TX, USA", City: "Austin", Region: "TX", Country: "USA"},
		{Raw: "Dublin, Leinster", City: "Dublin", Region: "Leinster"},
		{Raw: "Remote"},
		{Raw: "a,b,c,d"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("locations = %+v, want %+v", got, want)
	}
}

func TestGreenhouseSalary(t *testing.T) {
	tests := []struct {
		name, detail, currency string
		min, max               int64
	}{
		{name: "two ranges, other currency ignored", currency: "USD", min: 90000, max: 200000, detail: `{"pay_input_ranges":[
			{"min_cents":10000000,"max_cents":15000000,"currency_type":"USD"},
			{"min_cents":100,"max_cents":999999999,"currency_type":"EUR"},
			{"min_cents":9000000,"max_cents":20000000,"currency_type":"USD"}]}`},
		{name: "missing max", detail: `{"pay_input_ranges":[{"min_cents":100,"currency_type":"USD"}]}`},
		{name: "missing min", detail: `{"pay_input_ranges":[{"max_cents":100,"currency_type":"USD"}]}`},
		{name: "no ranges", detail: `{}`},
		{name: "no detail"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parse(t, `{}`, tt.detail)
			if got.SalaryCurrency != tt.currency || got.SalaryPeriod != "" {
				t.Errorf("currency = %q period = %q", got.SalaryCurrency, got.SalaryPeriod)
			}
			if tt.currency == "" {
				if got.SalaryMin != nil || got.SalaryMax != nil {
					t.Errorf("salary = %v %v, want none", got.SalaryMin, got.SalaryMax)
				}
				return
			}
			if got.SalaryMin == nil || got.SalaryMax == nil || *got.SalaryMin != tt.min || *got.SalaryMax != tt.max {
				t.Errorf("salary = %v %v", got.SalaryMin, got.SalaryMax)
			}
		})
	}
}
