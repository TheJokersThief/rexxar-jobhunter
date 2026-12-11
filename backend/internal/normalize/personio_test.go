package normalize_test

import (
	"slices"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestPersonio(t *testing.T) {
	n, err := normalize.Personio([]byte(`<position>
		<id>1</id>
		<office>Berlin - Berliner Straße 80, 13189 Berlin</office>
		<additionalOffices><office>Munich</office><office> </office></additionalOffices>
		<department>Games &amp; Play</department>
		<name>Specialist</name>
		<jobDescriptions><jobDescription><name>Your Responsibilities</name>
			<value><![CDATA[<ul><li><p>Manage &amp; ship</p></li></ul>]]></value></jobDescription></jobDescriptions>
		<employmentType>permanent</employmentType>
		<schedule>full-time</schedule>
		<createdAt>2026-11-20T10:14:51+01:00</createdAt>
		<salaryInformation><min>33000.00</min><max>38000.00</max><currencyCode>EUR</currencyCode><type>yearly</type></salaryInformation>
	</position>`))
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "Specialist" || n.Department != "Games & Play" || n.EmploymentType != "full_time" {
		t.Errorf("%q %q %q", n.Title, n.Department, n.EmploymentType)
	}
	if n.Description != "Your Responsibilities\nManage & ship" || n.Markup != "## Your Responsibilities\n- Manage & ship" {
		t.Errorf("description %q, markup %q", n.Description, n.Markup)
	}
	want := []store.Location{{Raw: "Berlin - Berliner Straße 80, 13189 Berlin"}, {Raw: "Munich"}}
	if !slices.Equal(n.Locations, want) {
		t.Errorf("locations = %+v", n.Locations)
	}
	if n.SalaryMin == nil || *n.SalaryMin != 33000 || *n.SalaryMax != 38000 || n.SalaryCurrency != "EUR" {
		t.Errorf("salary = %v %v %q", n.SalaryMin, n.SalaryMax, n.SalaryCurrency)
	}
	if n.BoardCreatedAt == nil || !n.BoardCreatedAt.Equal(time.Date(2026, 11, 20, 9, 14, 51, 0, time.UTC)) {
		t.Errorf("created = %v", n.BoardCreatedAt)
	}
	// The feed does not state a Work Mode.
	if len(n.Candidates) != 0 {
		t.Errorf("candidates = %+v", n.Candidates)
	}
}

func TestPersonioEmploymentType(t *testing.T) {
	for _, tt := range []struct{ kind, schedule, want string }{
		{"permanent", "part-time", "part_time"},
		{"permanent", "full-or-part-time", "unknown"},
		{"intern", "full-time", "intern"},
		{"trainee", "full-time", "intern"},
		{"working_student", "part-time", "part_time"},
		{"fixed_term", "full-time", "temporary"},
		{"temporary", "", "temporary"},
		{"freelance", "full-time", "contract"},
		{"", "", "unknown"},
	} {
		n, err := normalize.Personio([]byte("<position><employmentType>" + tt.kind +
			"</employmentType><schedule>" + tt.schedule + "</schedule></position>"))
		if err != nil || n.EmploymentType != tt.want {
			t.Errorf("%q %q = %q, %v, want %q", tt.kind, tt.schedule, n.EmploymentType, err, tt.want)
		}
	}
}

func TestPersonioUnclearSalary(t *testing.T) {
	for _, s := range []string{
		"",
		"<min>3000</min><max>4000</max><currencyCode>EUR</currencyCode><type>monthly</type>",
		"<min>33000</min><currencyCode>EUR</currencyCode><type>yearly</type>",
		"<min>x</min><max>4000</max><currencyCode>EUR</currencyCode><type>yearly</type>",
		"<min>NaN</min><max>NaN</max><currencyCode>EUR</currencyCode><type>yearly</type>",
		"<min>33000</min><max>1e30</max><currencyCode>EUR</currencyCode><type>yearly</type>",
	} {
		n, err := normalize.Personio([]byte("<position><salaryInformation>" + s + "</salaryInformation></position>"))
		if err != nil || n.SalaryMin != nil || n.SalaryCurrency != "" {
			t.Errorf("%s = %+v, %v", s, n.SalaryMin, err)
		}
	}
}
