package jobapi_test

import (
	"testing"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
)

func TestGetJobExplainsTheScore(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	acme := addCompany(t, db, "acme")
	id := addJob(t, db, acme, "go engineer", 1, 0)
	addJob(t, db, acme, "go manager", 2, 0)
	get := func(set int64) *jobv1.GetJobResponse {
		t.Helper()
		res, err := client.GetJob(t.Context(), connect.NewRequest(&jobv1.GetJobRequest{Id: id, RuleSetId: set}))
		if err != nil {
			t.Fatalf("GetJob: %v", err)
		}
		return res.Msg
	}

	if res := get(0); res.GetRuleSetId() != 0 || len(res.GetRules()) != 0 || len(res.GetJob().GetMatches()) != 0 {
		t.Errorf("no rule set: %v", res)
	}

	def := saveSet(t, db, "go", weight(5, "go"), weight(2, "rust"))
	// A Job that a require Rule drops still says why.
	other := saveSet(t, db, "rust", titleRule(rulesv1.RuleKind_RULE_KIND_REQUIRE, 0, "rust"), weight(3, "engineer"))

	res := get(0)
	m := res.GetJob().GetMatches()
	if res.GetRuleSetId() != def || res.GetJob().GetScore() != 5 || len(res.GetRules()) != 2 || len(m) != 2 {
		t.Fatalf("default: %v", res)
	}
	if m[0].GetOutcome() != jobv1.RuleOutcome_RULE_OUTCOME_MATCHED || m[0].GetPoints() != 5 ||
		m[1].GetOutcome() != jobv1.RuleOutcome_RULE_OUTCOME_NOT_MATCHED || m[1].GetPoints() != 0 {
		t.Errorf("matches = %v", m)
	}

	res = get(other)
	m = res.GetJob().GetMatches()
	if res.GetRuleSetId() != other || res.GetJob().GetScore() != 3 || len(m) != 2 || m[0].GetApplied() {
		t.Errorf("chosen: %v", res)
	}

	// A stale link names a Rule Set that is gone. The Job still shows.
	if res := get(999); res.GetRuleSetId() != 0 || res.GetJob().GetTitle() != "go engineer" {
		t.Errorf("gone rule set: %v", res)
	}

	_, err := client.GetJob(t.Context(), connect.NewRequest(&jobv1.GetJobRequest{Id: id, RuleSetId: -1}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("negative rule set id: %v", err)
	}
}
