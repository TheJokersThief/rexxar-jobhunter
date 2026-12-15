package mcpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The input schemas follow proto/rexxar/**/*.proto. The field names are those
// of the .proto files, which protojson accepts.
type (
	props  = map[string]any
	schema = map[string]any
)

func object(p props, required ...string) schema {
	s := schema{"type": "object", "additionalProperties": false}
	if p != nil {
		s["properties"] = p
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func typed(kind, description string) schema {
	s := schema{"type": kind}
	if description != "" {
		s["description"] = description
	}
	return s
}

func str(d string) schema     { return typed("string", d) }
func integer(d string) schema { return typed("integer", d) }
func boolean(d string) schema { return typed("boolean", d) }

func enum(values ...string) schema { return schema{"type": "string", "enum": values} }

func list(items schema) schema { return schema{"type": "array", "items": items} }

var (
	atsKind = enum("ATS_KIND_GREENHOUSE", "ATS_KIND_LEVER", "ATS_KIND_ASHBY", "ATS_KIND_PERSONIO",
		"ATS_KIND_WORKABLE", "ATS_KIND_SMARTRECRUITERS",
		"ATS_KIND_TEAMTAILOR", "ATS_KIND_CAREERS")

	ruleSet = object(props{
		"name":           str("Name of the Rule Set"),
		"schema_version": integer("The current version is 1"),
		"rules":          list(rule),
	})

	// Exactly one criterion field must be set.
	rule = object(props{
		"kind":            enum("RULE_KIND_REQUIRE", "RULE_KIND_EXCLUDE", "RULE_KIND_WEIGHT"),
		"include_unknown": boolean("Match a Job that lacks the data"),
		"name":            str("Optional name, at most 100 bytes. It changes no match"),
		"weight":          integer("Signed; only for RULE_KIND_WEIGHT, else 0"),
		"age":             object(props{"max_days": integer("")}),
		"location": object(props{
			"countries":    list(str("")),
			"cities":       list(str("")),
			"texts":        list(str("")),
			"allow_remote": boolean(""),
		}),
		"title": object(props{"values": list(str("")), "not_contains": boolean("")}),
		"salary": object(props{
			"min_amount": integer("Yearly"),
			"currency":   str("Three letters; required with min_amount"),
		}),
		"category": object(props{
			"dimension": enum("CATEGORY_DIMENSION_WORK_MODE", "CATEGORY_DIMENSION_MATURITY", "CATEGORY_DIMENSION_EMPLOYMENT_TYPE"),
			"values":    list(str("work mode: onsite, hybrid, remote. maturity: startup, scale-up, established, old-school. employment type: full_time, part_time, contract, temporary, intern.")),
		}),
		"red_flag": object(props{
			"min_severity": enum("RED_FLAG_SEVERITY_INFO", "RED_FLAG_SEVERITY_WARN", "RED_FLAG_SEVERITY_HIGH"),
			"flag_id":      str("Give this or min_severity"),
		}),
		"similar_to_starred": object(props{"min_similarity": typed("number", "More than 0, at most 1")}),
	}, "kind")

	byID    = object(props{"id": integer("")}, "id")
	redFlag = object(props{"job_id": integer(""), "flag_id": str("")}, "job_id", "flag_id")
	none    = object(nil)
)

type apiTool struct {
	name        string
	procedure   string
	description string
	readOnly    bool // else the tool is marked destructive
	input       schema
}

const (
	reads   = true
	changes = false
)

var apiTools = []apiTool{
	{"list_rule_sets", "ruleset.v1.RuleSetService/ListRuleSets", "List the saved Rule Sets.", reads, none},
	{"get_rule_set", "ruleset.v1.RuleSetService/GetRuleSet", "Get one Rule Set.", reads, byID},
	{"create_rule_set", "ruleset.v1.RuleSetService/CreateRuleSet", "Save a new Rule Set. The first one becomes the default.", changes,
		object(props{"rule_set": ruleSet}, "rule_set")},
	{"update_rule_set", "ruleset.v1.RuleSetService/UpdateRuleSet", "Replace a saved Rule Set. Send all of its Rules.", changes,
		object(props{"id": integer(""), "rule_set": ruleSet}, "id", "rule_set")},
	{"delete_rule_set", "ruleset.v1.RuleSetService/DeleteRuleSet", "Delete a Rule Set. The default one only when it is the last.", changes, byID},
	{"set_default_rule_set", "ruleset.v1.RuleSetService/SetDefaultRuleSet", "Make a Rule Set the default.", changes, byID},

	{"get_assessment_overview", "assess.v1.AssessService/GetOverview", "Get the Goals, the token total and the failed Assessments.", reads, none},
	{"set_goals", "assess.v1.AssessService/SetGoals", "Replace the Goals text.", changes,
		object(props{"goals": str("At most 8000 characters")}, "goals")},
	{"get_assessment", "assess.v1.AssessService/GetAssessment", "Get the Assessment of a Job.", reads,
		object(props{"job_id": integer("")}, "job_id")},
	{"assess_job", "assess.v1.AssessService/AssessJob", "Queue an LLM Assessment of one Job. SPENDS MONEY.", changes,
		object(props{"job_id": integer("")}, "job_id")},
	{"assess_rule_set", "assess.v1.AssessService/AssessRuleSet", "Queue LLM Assessments of the Jobs that pass a Rule Set. SPENDS MONEY.", changes,
		object(props{"rule_set_id": integer("0 means the default Rule Set")})},

	{"preview_company", "company.v1.CompanyService/PreviewCompany", "Read a job board and save nothing. Give url, or ats_kind and slug.", reads,
		object(props{"url": str("Greenhouse, Lever, Ashby, Personio, Workable, SmartRecruiters or Teamtailor board, or the sitemap of a careers site"), "ats_kind": atsKind, "slug": str("")})},
	{"add_company", "company.v1.CompanyService/AddCompany", "Follow a Company. Give url, or ats_kind and slug.", changes,
		object(props{"url": str("Greenhouse, Lever, Ashby, Personio, Workable, SmartRecruiters or Teamtailor board, or the sitemap of a careers site"), "name": str(""), "ats_kind": atsKind, "slug": str("")})},
	{"list_companies", "company.v1.CompanyService/ListCompanies", "List the Companies and their Poll status.", reads, none},
	{"set_company_enabled", "company.v1.CompanyService/SetCompanyEnabled", "Start or stop the Polls of a Company.", changes,
		object(props{"id": integer(""), "enabled": boolean("")}, "id", "enabled")},
	{"set_company_maturity", "company.v1.CompanyService/SetCompanyMaturity", "Set the maturity of a Company.", changes,
		object(props{"id": integer(""), "maturity": enum("", "startup", "scale-up", "established", "old-school")}, "id", "maturity")},

	{"poll_company", "company.v1.CompanyService/PollCompany", "Poll the job board of an enabled Company now.", changes, byID},
	{"poll_all_companies", "company.v1.CompanyService/PollAllCompanies", "Poll the job boards of all enabled Companies. They start over some minutes.", changes, none},

	{"get_pipeline_status", "pipeline.v1.PipelineService/GetPipelineStatus", "Queue depth, dead item count and last Poll time.", reads, none},
	{"list_dead_work_items", "pipeline.v1.PipelineService/ListDeadWorkItems", "List the Work Items that failed too often.", reads,
		object(props{"page_size": integer("0 means 50, at most 200"), "page_token": str("")})},
	{"retry_work_item", "pipeline.v1.PipelineService/RetryWorkItem", "Queue a dead Work Item again.", changes, byID},
	{"rerun_normalizer", "pipeline.v1.PipelineService/RerunNormalizer", "Normalize again the Jobs that older rules normalized.", changes,
		object(props{"company_id": integer("0 means all Companies")})},

	{"list_jobs", "job.v1.JobService/ListJobs", "Score Jobs with a Rule Set and return one page. Give rule_set_id, or an unsaved definition, or neither for the default.", reads,
		object(props{
			"page_size":               integer("0 means 50, at most 200"),
			"page_token":              str("next_page_token of the page before"),
			"rule_set_id":             integer(""),
			"definition":              ruleSet,
			"show_closed":             boolean(""),
			"show_ignored":            boolean(""),
			"show_disabled_companies": boolean(""),
			"sort":                    enum("JOB_SORT_SCORE", "JOB_SORT_AGE", "JOB_SORT_TITLE", "JOB_SORT_STARRED", "JOB_SORT_APPLIED"),
			"new_only":                boolean("Only the New Jobs (the Inbox)"),
			"starred_only":            boolean("Only the Shortlist, with closed and ignored Jobs. Rules score but hide nothing. JOB_SORT_STARRED needs it."),
			"applied_only":            boolean("Only the Applied Jobs, with closed and ignored Jobs. Rules score but hide nothing. JOB_SORT_APPLIED needs it."),
		})},
	{"get_job", "job.v1.JobService/GetJob", "Get one Job with its description, Categories, Red Flags, history and why it has its Score.", reads,
		object(props{"id": integer(""), "rule_set_id": integer("0 means the default Rule Set")}, "id")},
	{"set_job_ignored", "job.v1.JobService/SetJobIgnored", "Hide a Job, or show it again.", changes,
		object(props{"id": integer(""), "ignored": boolean("")}, "id", "ignored")},
	{"set_job_work_mode", "job.v1.JobService/SetJobWorkMode", "Override the work mode of a Job. Empty removes the Override.", changes,
		object(props{"id": integer(""), "work_mode": enum("", "onsite", "hybrid", "remote")}, "id", "work_mode")},
	{"set_job_starred", "job.v1.JobService/SetJobStarred", "Put a Job on the Shortlist (star it), or remove it.", changes,
		object(props{"id": integer(""), "starred": boolean("")}, "id", "starred")},
	{"set_job_applied", "job.v1.JobService/SetJobApplied", "Mark a Job as Applied (it leaves the Inbox and the Shortlist), or remove the mark.", changes,
		object(props{"id": integer(""), "applied": boolean("")}, "id", "applied")},
	{"dismiss_red_flag", "job.v1.JobService/DismissRedFlag", "Dismiss a Red Flag of a Job.", changes, redFlag},
	{"undismiss_red_flag", "job.v1.JobService/UndismissRedFlag", "Show a dismissed Red Flag again.", changes, redFlag},
}

func readOnly() *mcp.ToolAnnotations { return &mcp.ToolAnnotations{ReadOnlyHint: true} }

func addAPITools(server *mcp.Server, api http.Handler) {
	for _, tool := range apiTools {
		annotations := readOnly()
		if !tool.readOnly {
			destructive := true
			annotations = &mcp.ToolAnnotations{DestructiveHint: &destructive}
		}
		path := "/rexxar." + tool.procedure
		server.AddTool(&mcp.Tool{
			Name:        tool.name,
			Description: tool.description,
			InputSchema: tool.input,
			Annotations: annotations,
		}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return result(post(ctx, api, path, req.Params.Arguments))
		})
	}
}

// post makes one Connect call with the JSON protocol, in process. It does not
// pass the token check: the caller of the MCP endpoint passed it already.
func post(ctx context.Context, api http.Handler, path string, body []byte) (string, error) {
	if len(body) == 0 || string(body) == "null" {
		body = []byte("{}")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, path, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		var failure struct{ Code, Message string }
		if json.Unmarshal(res.Body.Bytes(), &failure) != nil || failure.Message == "" {
			return "", fmt.Errorf("the server answered %d %s", res.Code, http.StatusText(res.Code))
		}
		return "", fmt.Errorf("%s: %s", failure.Code, failure.Message)
	}
	return res.Body.String(), nil
}
