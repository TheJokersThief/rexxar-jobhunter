package normalize_test

import (
	"fmt"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
)

func TestLeverEmploymentType(t *testing.T) {
	for commitment, want := range map[string]string{
		"Full-time": "full_time", "Regular Full Time (Salary)": "full_time", "Part time": "part_time",
		"Internship": "intern", "Full-time Intern": "intern", "Contractor": "contract", "Fixed-Term": "temporary",
		"Internal": "unknown", "Remote": "unknown", "Scholarship": "unknown", "Full-time or Part-time": "unknown", "": "unknown",
	} {
		n, err := normalize.Lever(fmt.Appendf(nil, `{"categories":{"commitment":%q}}`, commitment))
		if err != nil || n.EmploymentType != want {
			t.Errorf("%q = %q, %v; want %q", commitment, n.EmploymentType, err, want)
		}
	}
}

func TestAshbyEmploymentType(t *testing.T) {
	for in, want := range map[string]string{
		"FullTime": "full_time", "PartTime": "part_time", "Intern": "intern",
		"Contract": "contract", "Temporary": "temporary", "Other": "unknown", "": "unknown",
	} {
		n, err := normalize.Ashby(fmt.Appendf(nil, `{"employmentType":%q}`, in))
		if err != nil || n.EmploymentType != want {
			t.Errorf("%q = %q, %v; want %q", in, n.EmploymentType, err, want)
		}
	}
}

// Only a yearly minimum and maximum with a currency is a salary. Amounts that
// round to zero or do not fit an integer are not one.
func TestLeverAndAshbyUnclearSalary(t *testing.T) {
	for _, r := range []string{
		`{"min":30,"max":40,"currency":"USD","interval":"per-hour-wage"}`,
		`{"min":80000,"max":90000,"currency":"USD"}`,
		`{"min":80000,"currency":"USD","interval":"per-year-salary"}`,
		`{"min":80000,"max":90000,"interval":"per-year-salary"}`,
		`{"min":0,"max":0,"currency":"USD","interval":"per-year-salary"}`,
		`{"min":0.5,"max":0.9,"currency":"USD","interval":"per-year-salary"}`,
		`{"min":80000,"max":1e30,"currency":"USD","interval":"per-year-salary"}`,
	} {
		n, err := normalize.Lever([]byte(`{"salaryRange":` + r + `}`))
		if err != nil || n.SalaryMin != nil || n.SalaryMax != nil || n.SalaryCurrency != "" {
			t.Errorf("lever %s = %+v, %v", r, n, err)
		}
	}
	for _, c := range []string{
		`{"compensationType":"Salary","interval":"1 HOUR","currencyCode":"USD","minValue":30,"maxValue":40}`,
		`{"compensationType":"Salary","interval":"1 YEAR","currencyCode":"USD","minValue":80000,"maxValue":null}`,
		`{"compensationType":"Salary","interval":"1 YEAR","currencyCode":"USD","minValue":80000,"maxValue":1e17}`,
		`{"compensationType":"Bonus","interval":"1 YEAR","currencyCode":"USD","minValue":1,"maxValue":2}`,
	} {
		n, err := normalize.Ashby([]byte(`{"compensation":{"summaryComponents":[` + c + `]}}`))
		if err != nil || n.SalaryMin != nil || n.SalaryMax != nil || n.SalaryCurrency != "" {
			t.Errorf("ashby %s = %+v, %v", c, n, err)
		}
	}
}
