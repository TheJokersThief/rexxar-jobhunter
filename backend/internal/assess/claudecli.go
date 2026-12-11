package assess

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// The variables that claude can get. All others stay with the server: its
// secrets, and the keys and endpoints that make claude bill an API account in
// place of the subscription of the user.
var claudeEnvironment = []string{
	"HOME", "USER", "LOGNAME", "PATH", "TMPDIR", "LANG", "LC_ALL", "LC_CTYPE", "CLAUDE_CONFIG_DIR",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy", "NODE_EXTRA_CA_CERTS",
}

// claude reads the file that "@path" in its input names, even without tools.
// It does not know the fullwidth "＠", so no text goes to it with an "@".
const (
	at         = "@"
	harmlessAt = "＠"
)

type claudeCLIProvider struct {
	path  string
	model string
}

// NewClaudeCLI returns the Provider that runs the claude CLI of the user, which
// signs in by itself. The server never sees a Claude credential.
func NewClaudeCLI(model string) (Provider, error) {
	path, err := exec.LookPath("claude")
	if err != nil {
		return nil, errors.New("claude is not on PATH: install Claude Code on the machine of the server")
	}
	return &claudeCLIProvider{path: path, model: model}, nil
}

type claudeResult struct {
	IsError   bool   `json:"is_error"`
	APIStatus int    `json:"api_error_status"`
	APIError  string `json:"api_error"`
	// StopReason is of the last message of the model.
	StopReason       string          `json:"stop_reason"`
	StructuredOutput json.RawMessage `json:"structured_output"`
	Usage            struct {
		InputTokens         int64 `json:"input_tokens"`
		CacheCreationTokens int64 `json:"cache_creation_input_tokens"`
		CacheReadTokens     int64 `json:"cache_read_input_tokens"`
		OutputTokens        int64 `json:"output_tokens"`
	} `json:"usage"`
}

func (p *claudeCLIProvider) Assess(ctx context.Context, in Input) (Output, error) {
	out := Output{Model: p.model}
	res, err := p.run(ctx, in)
	if err != nil {
		return out, err
	}
	u := res.Usage
	out.InputTokens = u.InputTokens + u.CacheCreationTokens + u.CacheReadTokens
	out.OutputTokens = u.OutputTokens
	// The text of claude is not shown, because it can repeat the request.
	switch {
	case res.APIStatus == 429:
		return out, errors.New("the Claude usage limit is reached (HTTP 429)")
	case res.APIStatus == 401 || res.APIError == "no_credential":
		return out, errors.New("claude is not signed in: run claude on the machine of the server and use /login")
	case res.APIStatus != 0:
		return out, fmt.Errorf("the provider answered HTTP %d", res.APIStatus)
	case res.StopReason == "refusal":
		return out, errors.New("the model refused to assess this Job")
	case res.IsError:
		return out, errors.New("claude reported an error")
	case len(res.StructuredOutput) == 0:
		return out, errors.New("the answer is not valid: it has no structured output")
	}
	if err := decode(string(res.StructuredOutput), &out); err != nil {
		return out, err
	}
	// The evidence must be in the posting character for character.
	restore := func(s string) string { return strings.ReplaceAll(s, harmlessAt, at) }
	out.Rationale = restore(out.Rationale)
	for i, f := range out.RedFlags {
		out.RedFlags[i].Reason, out.RedFlags[i].Evidence = restore(f.Reason), restore(f.Evidence)
	}
	return out, nil
}

// run starts one claude in an empty directory and reads its result. The posting
// is untrusted, so claude gets no tools, no MCP servers, no settings and no
// customizations, and it gets the posting on stdin only.
func (p *claudeCLIProvider) run(ctx context.Context, in Input) (claudeResult, error) {
	var res claudeResult
	// userPrompt starts with a tag, so a posting cannot start the input with a
	// "/" command or a "!" or "#" mode.
	harmless := func(s string) string { return strings.ReplaceAll(s, at, harmlessAt) }
	prompt, err := userPrompt(Input{JobText: harmless(in.JobText), Goals: harmless(in.Goals)})
	if err != nil {
		return res, err
	}
	shape, err := json.Marshal(schema())
	if err != nil {
		return res, err
	}
	dir, err := os.MkdirTemp("", "rexxar-claude-*")
	if err != nil {
		return res, fmt.Errorf("make the directory of claude: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// No shell reads the arguments, and none of them comes from a posting.
	cmd := exec.CommandContext(ctx, p.path, //nolint:gosec // The path is from PATH, the model from the user.
		"-p", "--model", p.model, "--tools", "", "--strict-mcp-config", "--setting-sources", "",
		"--safe-mode", "--restricted", "--no-session-persistence", "--system-prompt", systemPrompt,
		"--output-format", "json", "--json-schema", string(shape))
	cmd.Dir = dir
	cmd.Env = claudeEnv()
	cmd.Stdin = strings.NewReader(prompt)
	stdout := &bounded{full: cancel}
	cmd.Stdout = stdout
	// claude can start processes of its own, which must end with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	kill := func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Cancel = kill
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		return res, errors.New("claude did not start")
	}
	err = cmd.Wait()
	_ = kill()

	switch {
	case stdout.over:
		return res, errTooLarge
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return res, errors.New("the provider did not answer in time")
	case ctx.Err() != nil:
		return res, errors.New("the call to the provider was stopped")
	}
	// A failed call also prints a result, which says why.
	if json.Unmarshal(stdout.data.Bytes(), &res) == nil && (err == nil || res.IsError) {
		return res, nil
	}
	if err != nil {
		return claudeResult{}, fmt.Errorf("claude failed (%w): see that it is up to date", err)
	}
	return claudeResult{}, errors.New("the answer is not valid JSON")
}

func claudeEnv() []string {
	// The first one stops claude from adding files to the request by itself.
	// The second one leaves the retries to the queue.
	env := []string{"CLAUDE_CODE_DISABLE_ATTACHMENTS=1", "CLAUDE_CODE_MAX_RETRIES=0"}
	for _, name := range claudeEnvironment {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

// bounded keeps at most maxResponseBytes, and calls full when there is more.
type bounded struct {
	data bytes.Buffer
	over bool
	full func()
}

func (b *bounded) Write(p []byte) (int, error) {
	if b.data.Len()+len(p) > maxResponseBytes {
		b.over = true
		b.full()
		return 0, errTooLarge
	}
	return b.data.Write(p)
}
