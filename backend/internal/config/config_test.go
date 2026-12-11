package config_test

import (
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/config"
)

func load(env map[string]string, args ...string) (config.Config, error) {
	return config.Load(args, func(name string) (string, bool) {
		value, ok := env[name]
		return value, ok
	}, io.Discard)
}

func TestDefaults(t *testing.T) {
	got, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		Addr: "127.0.0.1:8080", DBPath: "rexxar.db", BackupDir: "backups", BackupKeep: 7,
		PerHostLimit: 1, PollInterval: 6 * time.Hour, SeedCompanies: true,
		ClusterSimilarity: 0.8, ClusterMinSize: 3, LLMRunCap: 20,
	}
	if got != want {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestOnlyTheSwitchTurnsEmbeddingsOn(t *testing.T) {
	for name, got := range map[string]struct {
		env  map[string]string
		args []string
		want bool
	}{
		"nothing":               {},
		"model path flag":       {args: []string{"-model-path", "dir"}},
		"model path variable":   {env: map[string]string{"REXXAR_MODEL_PATH": "dir"}},
		"empty variable":        {env: map[string]string{"REXXAR_EMBEDDINGS": ""}},
		"switch":                {args: []string{"-embeddings"}, want: true},
		"variable":              {env: map[string]string{"REXXAR_EMBEDDINGS": "true"}, want: true},
		"variable beats switch": {args: []string{"-embeddings"}, env: map[string]string{"REXXAR_EMBEDDINGS": "false"}},
	} {
		c, err := load(got.env, got.args...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.Embeddings != got.want {
			t.Errorf("%s: Embeddings = %v, want %v", name, c.Embeddings, got.want)
		}
	}
}

func TestOnlyTheSwitchTurnsMCPOn(t *testing.T) {
	for name, got := range map[string]struct {
		env  map[string]string
		args []string
		want bool
	}{
		"nothing":  {},
		"switch":   {args: []string{"-mcp"}, want: true},
		"variable": {env: map[string]string{"REXXAR_MCP": "true"}, want: true},
	} {
		c, err := load(got.env, got.args...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.MCP != got.want {
			t.Errorf("%s: MCP = %v, want %v", name, c.MCP, got.want)
		}
	}
}

var flags = []string{
	"-addr", "127.0.0.1:1", "-db", "flag.db", "-backup-dir", "flag-backups", "-backup-keep", "3", "-per-host-limit", "2", "-poll-interval", "1h",
	"-embeddings", "-model-path", "flag.onnx", "-seed-companies=false",
	"-llm-provider", "openai", "-llm-model", "flag-model", "-llm-base-url", "http://flag.example",
}

func TestFlags(t *testing.T) {
	got, err := load(nil, flags...)
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		Addr: "127.0.0.1:1", DBPath: "flag.db", BackupDir: "flag-backups", BackupKeep: 3, PerHostLimit: 2, PollInterval: time.Hour,
		Embeddings: true, ModelPath: "flag.onnx",
		ClusterSimilarity: 0.8, ClusterMinSize: 3, LLMRunCap: 20,
		LLMProvider: "openai", LLMModel: "flag-model", LLMBaseURL: "http://flag.example",
	}
	if got != want {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestEnvironmentOverridesFlags(t *testing.T) {
	got, err := load(map[string]string{
		"REXXAR_ADDR":           "0.0.0.0:2",
		"REXXAR_DB":             "env.db",
		"REXXAR_BACKUP_DIR":     "env-backups",
		"REXXAR_BACKUP_KEEP":    "4",
		"REXXAR_PER_HOST_LIMIT": "3",
		"REXXAR_POLL_INTERVAL":  "2h",
		"REXXAR_EMBEDDINGS":     "false",
		"REXXAR_MODEL_PATH":     "env.onnx",
		"REXXAR_SEED_COMPANIES": "true",
		"REXXAR_LLM_PROVIDER":   "anthropic",
		"REXXAR_LLM_MODEL":      "env-model",
		"REXXAR_LLM_BASE_URL":   "https://env.example/v1",
		"REXXAR_LLM_RUN_CAP":    "9",
	}, flags...)
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		Addr: "0.0.0.0:2", DBPath: "env.db", BackupDir: "env-backups", BackupKeep: 4, PerHostLimit: 3, PollInterval: 2 * time.Hour,
		ModelPath:         "env.onnx",
		SeedCompanies:     true,
		ClusterSimilarity: 0.8, ClusterMinSize: 3, LLMRunCap: 9,
		LLMProvider: "anthropic", LLMModel: "env-model", LLMBaseURL: "https://env.example/v1",
	}
	if got != want {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestCompaniesAreSeededUnlessTurnedOff(t *testing.T) {
	for name, got := range map[string]struct {
		env  map[string]string
		args []string
		want bool
	}{
		"default":  {want: true},
		"flag":     {args: []string{"-seed-companies=false"}},
		"variable": {env: map[string]string{"REXXAR_SEED_COMPANIES": "false"}},
	} {
		c, err := load(got.env, got.args...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.SeedCompanies != got.want {
			t.Errorf("%s: SeedCompanies = %v, want %v", name, c.SeedCompanies, got.want)
		}
	}
}

// A compose file that passes a variable through sets it to "" when it has no
// value.
func TestEmptyVariableDoesNotOverride(t *testing.T) {
	got, err := load(map[string]string{"REXXAR_DB": ""}, "-db", "flag.db")
	if err != nil || got.DBPath != "flag.db" {
		t.Errorf("Load = %q, %v, want flag.db", got.DBPath, err)
	}
}

func secretFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSecrets(t *testing.T) {
	got, err := load(map[string]string{
		"REXXAR_ACCESS_TOKEN":     "s3cret",
		"REXXAR_LLM_API_KEY_FILE": secretFile(t, "key-from-file\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != "s3cret" || got.LLMAPIKey != "key-from-file" {
		t.Errorf("token = %q, key = %q", got.AccessToken, got.LLMAPIKey)
	}
	got, err = load(map[string]string{
		"REXXAR_ACCESS_TOKEN_FILE": secretFile(t, "file-token\r\n"),
		"REXXAR_LLM_API_KEY":       "env-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != "file-token" || got.LLMAPIKey != "env-key" {
		t.Errorf("token = %q, key = %q", got.AccessToken, got.LLMAPIKey)
	}
}

func TestSecretsHaveNoFlag(t *testing.T) {
	for _, name := range []string{"-access-token", "-llm-api-key"} {
		if _, err := load(nil, name, "x"); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestHelp(t *testing.T) {
	if _, err := load(nil, "-h"); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("err = %v, want flag.ErrHelp", err)
	}
}

func TestInvalid(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	cases := map[string]struct {
		env  map[string]string
		args []string
		want string
	}{
		"address without port": {args: []string{"-addr", "localhost"}, want: "addr"},
		"empty database path":  {args: []string{"-db", ""}, want: "db"},
		"per-host zero":        {args: []string{"-per-host-limit", "0"}, want: "per-host-limit"},
		"per-host too large":   {env: map[string]string{"REXXAR_PER_HOST_LIMIT": "1000"}, want: "per-host-limit"},
		"per-host text":        {env: map[string]string{"REXXAR_PER_HOST_LIMIT": "many"}, want: "REXXAR_PER_HOST_LIMIT"},
		"interval too short":   {args: []string{"-poll-interval", "1s"}, want: "poll-interval"},
		"interval no unit":     {env: map[string]string{"REXXAR_POLL_INTERVAL": "6"}, want: "REXXAR_POLL_INTERVAL"},
		"embeddings":           {env: map[string]string{"REXXAR_EMBEDDINGS": "maybe"}, want: "REXXAR_EMBEDDINGS"},
		"stray argument":       {args: []string{"-embeddings", "false"}, want: "argument"},
		"model, no provider":   {args: []string{"-llm-model", "m"}, want: "llm-provider"},
		"URL, no provider":     {args: []string{"-llm-base-url", "http://a.example"}, want: "llm-provider"},
		"URL without scheme":   {args: []string{"-llm-provider", "openai", "-llm-model", "m", "-llm-base-url", "a.example"}, want: "llm-base-url"},
		"URL with password": {
			args: []string{"-llm-provider", "openai", "-llm-model", "m", "-llm-base-url", "http://u:hunter2@a.example"}, want: "llm-base-url",
		},
		"URL that does not parse": {
			args: []string{"-llm-provider", "openai", "-llm-model", "m", "-llm-base-url", "http://u:hunter2@a b"}, want: "llm-base-url",
		},
		"provider, no model": {args: []string{"-llm-provider", "anthropic"}, want: "llm-model"},
		"unknown provider":   {args: []string{"-llm-provider", "p", "-llm-model", "m"}, want: "llm-provider"},
		"openai without URL": {args: []string{"-llm-provider", "openai", "-llm-model", "m"}, want: "llm-base-url"},
		"anthropic without key": {
			args: []string{"-llm-provider", "anthropic", "-llm-model", "m"}, want: "REXXAR_LLM_API_KEY",
		},
		"run cap zero":      {args: []string{"-llm-run-cap", "0"}, want: "llm-run-cap"},
		"run cap too large": {args: []string{"-llm-run-cap", "100000"}, want: "llm-run-cap"},
		"token empty":       {env: map[string]string{"REXXAR_ACCESS_TOKEN": ""}, want: "REXXAR_ACCESS_TOKEN"},
		"token with space": {
			env: map[string]string{"REXXAR_ACCESS_TOKEN": "hunter2 x"}, want: "REXXAR_ACCESS_TOKEN",
		},
		"token and file": {
			env:  map[string]string{"REXXAR_ACCESS_TOKEN": "hunter2", "REXXAR_ACCESS_TOKEN_FILE": missing},
			want: "REXXAR_ACCESS_TOKEN_FILE",
		},
		"file missing": {env: map[string]string{"REXXAR_ACCESS_TOKEN_FILE": missing}, want: "REXXAR_ACCESS_TOKEN_FILE"},
		"token as the file path": {
			env: map[string]string{"REXXAR_ACCESS_TOKEN_FILE": "hunter2"}, want: "REXXAR_ACCESS_TOKEN_FILE",
		},
		"file empty": {
			env: map[string]string{"REXXAR_LLM_API_KEY_FILE": secretFile(t, "\n")}, want: "REXXAR_LLM_API_KEY_FILE",
		},
		"file path empty": {env: map[string]string{"REXXAR_ACCESS_TOKEN_FILE": ""}, want: "REXXAR_ACCESS_TOKEN_FILE"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := load(c.env, c.args...)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want one that names %q", err, c.want)
			}
			if strings.Contains(err.Error(), "hunter2") {
				t.Errorf("the error shows a secret: %v", err)
			}
		})
	}
}

func TestBackupSettings(t *testing.T) {
	got, err := load(nil, "-db", "/data/rexxar.db")
	if err != nil || got.BackupDir != "/data/backups" {
		t.Errorf("BackupDir = %q, %v, want /data/backups", got.BackupDir, err)
	}
	// Retention of nothing would remove the backup that was just made.
	if _, err := load(nil, "-backup-keep", "0"); err == nil {
		t.Error("Load accepts -backup-keep 0")
	}
}

func TestClusterSettings(t *testing.T) {
	c, err := load(map[string]string{"REXXAR_CLUSTER_SIMILARITY": "0.7"}, "-cluster-min-size", "5")
	if err != nil || c.ClusterSimilarity != 0.7 || c.ClusterMinSize != 5 {
		t.Errorf("Load = %+v, %v", c, err)
	}
	for _, args := range [][]string{
		{"-cluster-similarity", "0"},
		{"-cluster-similarity", "1.1"},
		{"-cluster-similarity", "NaN"},
		{"-cluster-min-size", "1"},
	} {
		if _, err := load(nil, args...); err == nil {
			t.Errorf("Load(%v) gave no error", args)
		}
	}
}

func TestAssessmentNeedsAProviderAndAModel(t *testing.T) {
	c, err := load(map[string]string{"REXXAR_LLM_API_KEY": "k"})
	if err != nil || c.Assessment() {
		t.Errorf("a key alone: %v, %v", c.Assessment(), err)
	}
	c, err = load(map[string]string{"REXXAR_LLM_API_KEY": "k"}, "-llm-provider", "anthropic", "-llm-model", "m")
	if err != nil || !c.Assessment() {
		t.Errorf("provider and model: %v, %v", c.Assessment(), err)
	}
}

func TestClaudeCLINeedsAModelAndTakesNoKeyOrURL(t *testing.T) {
	flags := []string{"-llm-provider", "claude-cli", "-llm-model", "m"}
	got, err := load(nil, flags...)
	if err != nil || !got.Assessment() {
		t.Fatalf("Load = %+v, %v", got.Assessment(), err)
	}
	for name, test := range map[string]struct {
		env  map[string]string
		args []string
		want string
	}{
		"no model": {args: []string{"-llm-provider", "claude-cli"}, want: "llm-model"},
		"URL":      {args: append([]string{"-llm-base-url", "http://localhost:1"}, flags...), want: "llm-base-url"},
		"key":      {env: map[string]string{"REXXAR_LLM_API_KEY": "k"}, args: flags, want: "REXXAR_LLM_API_KEY"},
	} {
		if _, err := load(test.env, test.args...); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: err = %v, want %q", name, err, test.want)
		}
	}
}
