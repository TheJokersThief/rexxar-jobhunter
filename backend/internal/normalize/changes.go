package normalize

import (
	"slices"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Changes names the fields that differ between two Snapshot payloads of one
// Job. Only the newest detail of a Job is stored, so the payloads are read
// without it. A payload that cannot be read gives no names.
func Changes(kind store.ATSKind, before, after []byte) []string {
	a, errA := fromPayload(kind, before)
	b, errB := fromPayload(kind, after)
	if errA != nil || errB != nil {
		return nil
	}
	var out []string
	for _, field := range []struct {
		name    string
		changed bool
	}{
		{"title", a.Title != b.Title},
		{"department", a.Department != b.Department},
		{"team", a.Team != b.Team},
		{"description", a.Description != b.Description},
		{"locations", !slices.Equal(a.Locations, b.Locations)},
		{"salary", !equal(a.SalaryMin, b.SalaryMin) || !equal(a.SalaryMax, b.SalaryMax) ||
			a.SalaryCurrency != b.SalaryCurrency || a.SalaryPeriod != b.SalaryPeriod},
		{"employment_type", a.EmploymentType != b.EmploymentType},
	} {
		if field.changed {
			out = append(out, field.name)
		}
	}
	return out
}

func equal(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}
