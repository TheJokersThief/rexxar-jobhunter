package mcpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSetJobAppliedToolIsListed(t *testing.T) {
	_, _, session := serve(t)
	tool := tools(t, session)["set_job_applied"]
	if tool == nil {
		t.Fatal("set_job_applied is not listed")
	}
	if tool.Annotations.ReadOnlyHint {
		t.Error("set_job_applied must not be read only")
	}
}

func TestListJobsSchemaHasAppliedOnly(t *testing.T) {
	_, _, session := serve(t)
	encoded, err := json.Marshal(tools(t, session)["list_jobs"].InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"applied_only"`, "JOB_SORT_APPLIED"} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("list_jobs schema lacks %s", want)
		}
	}
}

func TestDescribeDataNotesJobApplied(t *testing.T) {
	_, _, session := serve(t)
	text, failed := call(t, session, "describe_data", nil)
	if failed || !strings.Contains(text, "CREATE TABLE job_applied") {
		t.Fatalf("describe_data lacks job_applied: %s", text)
	}
	if !strings.Contains(text, "-- The Applied Jobs") {
		t.Error("job_applied has no note")
	}
}
