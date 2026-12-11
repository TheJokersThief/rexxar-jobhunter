package mcpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	rulesetv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/ruleset/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/ruleset/v1/rulesetv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/assessapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/companyapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/jobapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/mcpapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/pipelineapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rulesetapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// serve runs the MCP endpoint and the real Connect handlers on one test server.
func serve(t *testing.T) (*httptest.Server, *store.Store, *mcp.ClientSession) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	api := http.NewServeMux()
	api.Handle(assessapi.Handler(db, nil, jobapi.RuleSetResult(db, "")))
	api.Handle(companyapi.Handler(db, &ats.Client{BaseURL: "http://127.0.0.1:0"}))
	api.Handle(jobapi.Handler(db))
	api.Handle(rulesetapi.Handler(db))
	api.Handle(pipelineapi.Handler(db))
	api.Handle(mcpapi.Handler(db, api, "test"))
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return server, db, session
}

// call runs a tool and returns its text and whether it is an error.
func call(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) (string, bool) {
	t.Helper()
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(res.Content) != 1 {
		t.Fatalf("%s: content = %v", name, res.Content)
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("%s: content = %T", name, res.Content[0])
	}
	return text.Text, res.IsError
}

func tools(t *testing.T, session *mcp.ClientSession) map[string]*mcp.Tool {
	t.Helper()
	res, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*mcp.Tool{}
	for _, tool := range res.Tools {
		byName[tool.Name] = tool
	}
	return byName
}

func TestToolsAreListedWithHints(t *testing.T) {
	_, _, session := serve(t)
	listed := tools(t, session)
	for name, readOnly := range map[string]bool{
		"describe_data": true, "query": true, "list_jobs": true, "list_rule_sets": true,
		"create_rule_set": false, "assess_job": false, "assess_rule_set": false, "retry_work_item": false,
		"poll_company": false, "poll_all_companies": false,
	} {
		tool := listed[name]
		if tool == nil {
			t.Errorf("%s is not listed", name)
			continue
		}
		destructive := tool.Annotations.DestructiveHint != nil && *tool.Annotations.DestructiveHint
		if tool.Annotations.ReadOnlyHint != readOnly || destructive == readOnly {
			t.Errorf("%s: annotations = %+v, want read only %v", name, tool.Annotations, readOnly)
		}
	}
}

func TestQueryCountsCompanies(t *testing.T) {
	_, db, session := serve(t)
	for _, slug := range []string{"acme", "initech"} {
		if _, err := db.CreateCompany(t.Context(), store.NewCompany{Name: slug, ATSKind: "greenhouse", Slug: slug}); err != nil {
			t.Fatal(err)
		}
	}
	text, failed := call(t, session, "query", map[string]any{"sql": "SELECT count(*) AS n FROM companies"})
	if want := `{"columns":["n"],"rows":[[2]],"truncated":false}`; failed || text != want {
		t.Errorf("query = %s (error %v), want %s", text, failed, want)
	}
	if text, failed := call(t, session, "query", map[string]any{"sql": "DELETE FROM companies"}); !failed {
		t.Errorf("DELETE = %s, want an error", text)
	}
}

func TestCreatedRuleSetIsListed(t *testing.T) {
	_, _, session := serve(t)
	text, failed := call(t, session, "create_rule_set", map[string]any{
		"rule_set": map[string]any{"name": "remote", "schema_version": 1},
	})
	if failed {
		t.Fatal(text)
	}
	if text, failed := call(t, session, "list_rule_sets", nil); failed || !strings.Contains(text, `"remote"`) {
		t.Errorf("list_rule_sets = %s", text)
	}
}

func TestACreatedRuleKeepsItsName(t *testing.T) {
	_, _, session := serve(t)
	text, failed := call(t, session, "create_rule_set", map[string]any{
		"rule_set": map[string]any{"name": "remote", "schema_version": 1, "rules": []any{map[string]any{
			"kind": "RULE_KIND_REQUIRE", "name": "Fresh", "age": map[string]any{"max_days": 7},
		}}},
	})
	if failed || !strings.Contains(text, `"Fresh"`) {
		t.Errorf("create_rule_set = %s", text)
	}
}

func TestInvalidRuleSetGivesTheMessageOfTheClient(t *testing.T) {
	server, _, session := serve(t)
	client := rulesetv1connect.NewRuleSetServiceClient(server.Client(), server.URL)
	_, err := client.CreateRuleSet(t.Context(), connect.NewRequest(&rulesetv1.CreateRuleSetRequest{
		RuleSet: &rulesv1.RuleSet{SchemaVersion: 1},
	}))
	if err == nil {
		t.Fatal("the client accepted a Rule Set without a name")
	}
	text, failed := call(t, session, "create_rule_set", map[string]any{"rule_set": map[string]any{"schema_version": 1}})
	if !failed || text != err.Error() {
		t.Errorf("create_rule_set = %q (error %v), want %q", text, failed, err.Error())
	}
}

func TestAssessWithoutAnLLMGivesTheServerError(t *testing.T) {
	_, _, session := serve(t)
	text, failed := call(t, session, "assess_job", map[string]any{"job_id": 1})
	if !failed || !strings.HasPrefix(text, "failed_precondition: ") {
		t.Errorf("assess_job = %q (error %v)", text, failed)
	}
}

func TestOrigin(t *testing.T) {
	server, _, _ := serve(t)
	status := func(origin string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/mcp",
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Origin", origin)
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	for _, origin := range []string{"http://attacker.example", "null", "http://127.0.0.1:1"} {
		if got := status(origin); got != http.StatusForbidden {
			t.Errorf("Origin %q = %d, want 403", origin, got)
		}
	}
	if got := status(server.URL); got != http.StatusOK {
		t.Errorf("own Origin = %d, want 200", got)
	}
}

// otherMethods names the tools whose name is not the one of their method.
var otherMethods = map[string]string{"get_assessment_overview": "GetOverview"}

func TestInputSchemasFollowTheProtos(t *testing.T) {
	_, _, session := serve(t)
	methods := map[string]protoreflect.MethodDescriptor{}
	protoregistry.GlobalFiles.RangeFiles(func(file protoreflect.FileDescriptor) bool {
		for i := range file.Services().Len() {
			service := file.Services().Get(i)
			for j := range service.Methods().Len() {
				method := service.Methods().Get(j)
				methods[string(method.Name())] = method
			}
		}
		return true
	})

	var check func(path string, schema map[string]any, message protoreflect.MessageDescriptor)
	check = func(path string, schema map[string]any, message protoreflect.MessageDescriptor) {
		properties, _ := schema["properties"].(map[string]any)
		for name, value := range properties {
			field := message.Fields().ByName(protoreflect.Name(name))
			if field == nil {
				t.Errorf("%s.%s is not a field of %s", path, name, message.FullName())
				continue
			}
			sub, _ := value.(map[string]any)
			if items, ok := sub["items"].(map[string]any); ok {
				sub = items
			}
			if field.Message() != nil {
				check(path+"."+name, sub, field.Message())
			}
		}
	}
	for name, tool := range tools(t, session) {
		if name == "describe_data" || name == "query" {
			continue
		}
		method := otherMethods[name]
		if method == "" {
			for word := range strings.SplitSeq(name, "_") {
				method += strings.ToUpper(word[:1]) + word[1:]
			}
		}
		descriptor := methods[method]
		if descriptor == nil {
			t.Errorf("%s: no method %s", name, method)
			continue
		}
		encoded, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema map[string]any
		if err := json.Unmarshal(encoded, &schema); err != nil {
			t.Fatal(err)
		}
		check(name, schema, descriptor.Input())
	}
}

func TestDescribeDataHasTheSchemaAndEveryTerm(t *testing.T) {
	_, _, session := serve(t)
	text, failed := call(t, session, "describe_data", nil)
	if failed || !strings.Contains(text, "CREATE TABLE companies") {
		t.Fatalf("describe_data = %s", text)
	}
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "GLOSSARY.md"))
	if err != nil {
		t.Fatal(err)
	}
	terms := regexp.MustCompile(`(?m)^\*\*(.+)\*\*:`).FindAllStringSubmatch(string(source), -1)
	if len(terms) == 0 {
		t.Fatal("GLOSSARY.md has no terms")
	}
	for _, term := range terms {
		if !strings.Contains(text, "\n"+term[1]+": ") {
			t.Errorf("describe_data lacks the term %q", term[1])
		}
	}
}
