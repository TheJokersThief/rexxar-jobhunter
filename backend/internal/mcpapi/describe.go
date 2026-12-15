package mcpapi

import (
	"context"
	"strings"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

var tableNotes = map[string]string{
	"companies":               "Followed Companies. enabled=0 means not polled.",
	"company_poll_status":     "Only the latest Poll state of each Company; no Poll history.",
	"jobs":                    "One row per Job. state is open or closed. Times are RFC 3339 UTC. first_seen_at is when a Poll first saw it, or for a careers Job when its page was first read.",
	"job_locations":           "Locations of a Job, as written (raw) and parsed.",
	"job_attributes":          "Category values by source (ats, keyword, llm). job_overrides.work_mode wins over them.",
	"job_red_flags":           "Red Flags by source (rule, llm). Hide those in job_dismissed_red_flags.",
	"job_overrides":           "User Overrides: ignored and work_mode. Empty work_mode means none.",
	"job_dismissed_red_flags": "Red Flags that the user dismissed.",
	"job_details":             "Raw detail payload from the job board.",
	"snapshots":               "Raw payloads of a Job over time. A new row means that the content changed.",
	"work_items":              "Pipeline queue. status is queued, leased, done or dead.",
	"rule_sets":               "Saved Rule Sets; document is the protojson of a RuleSet. Jobs first seen after last_viewed_at are New; the first Rule Set starts with a time before all Jobs. Scores are not stored: use list_jobs.",
	"data_version":            "Internal change counter.",
	"job_embeddings":          "Vectors of Jobs, for similarity.",
	"job_stars":               "The Shortlist: Jobs that the user starred. starred_at is empty for an old star.",
	"job_applied":             "The Applied Jobs: Jobs that the user applied to. applied_at is the time of the mark.",
	"assessment_goals":        "The user's Goals text.",
	"assessments":             "The latest LLM Assessment of each Job.",
	"assessment_usage":        "Token total of all LLM calls.",
	"app_metadata":            "Install data.",
}

// A copy of the terms in GLOSSARY.md of the repository.
const glossary = `Company: an employer the user follows; ATS kind and slug locate its job board.
Job: one role at a Company. A role reposted under a new id is a new Job.
Snapshot: one raw payload of a Job as fetched in a Poll.
Poll: one fetch of one Company's job board.
Open: the Job appeared in the latest successful Poll. A Closed Job reopens if it returns under the same id.
Closed: the Job is absent from a successful Poll. A failed Poll never closes a Job.
Category: a labelled value on one dimension. Maturity (startup, scale-up, established, old-school) belongs to a Company; work mode (onsite, hybrid, remote) to a Job.
Red Flag: a warning on a Job, with a reason and evidence. Its source is rule or llm.
Rule: one deterministic test or weighted criterion on a Job.
Rule Set: a named, saved group of Rules, evaluated at query time to filter and sort Jobs.
Goals: the user's free text about an ideal job. Only the LLM Assessment reads it.
Score: the number a Rule Set gives a Job. Computed at query time, never stored.
Assessment: the stored result of one LLM run on a Job: Red Flags, Categories and Fit.
Fit: the LLM's rating of how well a Job matches the Goals.
Override: a value the user sets by hand. It always wins over computed values.
Work Item: one unit of queued pipeline work.
Inbox: the New Jobs that are Open and not ignored, best Score first. New means first seen after the Rule Set was last marked as seen (all Jobs for the first Rule Set until then), or in the last 3 days without a Rule Set.
Shortlist: the Jobs that the user starred.
Applied: the Jobs that the user applied to. An Applied Job leaves the Inbox and the Shortlist.`

const historyLimits = `Reopen history, Score history and the poll success rate are not kept.
The first Poll of a Company makes its whole backlog look new: leave that day out of "new Jobs" trends.`

// describe returns the live schema with notes, the glossary and the limits.
func describe(ctx context.Context, db *store.Store) (string, error) {
	tables, err := db.Schema(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# Schema\n")
	for _, table := range tables {
		b.WriteString("\n")
		if note := tableNotes[table.Name]; note != "" {
			b.WriteString("-- " + note + "\n")
		}
		b.WriteString(table.SQL + ";\n")
	}
	b.WriteString("\n# Glossary\n\n" + glossary + "\n\n# Limits of history\n\n" + historyLimits + "\n")
	return b.String(), nil
}
