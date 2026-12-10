package api_test

import (
	"context"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
)

func TestErrorText(t *testing.T) {
	for in, want := range map[string]string{ //nolint:gosec // Made-up credentials to redact.
		`Get "https://boards-api.greenhouse.io/v1/boards/acme/jobs?content=true": EOF`: `Get "https://boards-api.greenhouse.io/v1/boards/acme/jobs": EOF`,
		`proxy http://me:hunter2@proxy.lan:3128 refused`:                               `proxy http://proxy.lan:3128 refused`,
		`401: Bearer abc.def api_key=sk-123`:                                           `401: Bearer [redacted] api_key=[redacted]`,
		`read tcp 192.168.1.5:50123->1.2.3.4:443: i/o timeout`:                         `read tcp 1.2.3.4:443: i/o timeout`,
		`read tcp [fd00::5]:50123->[2606::1]:443: reset`:                               `read tcp [2606::1]:443: reset`,
		`lookup api.lever.co on 192.168.1.1:53: no such host`:                          `lookup api.lever.co: no such host`,
		`open /Users/me/jobs/rexxar.db: permission denied`:                             `open [path]: permission denied`,
		`ats: unexpected status 500`:                                                   `ats: unexpected status 500`,
	} {
		if got := api.ErrorText(in); got != want {
			t.Errorf("ErrorText(%q) = %q, want %q", in, got, want)
		}
	}
	if got := api.ErrorText(strings.Repeat("é", 600)); len([]rune(got)) != 500 {
		t.Errorf("length = %d", len([]rune(got)))
	}
}

func TestInternalTellsACallerWhoLeftFromAFault(t *testing.T) {
	left, cancel := context.WithCancel(t.Context())
	cancel()
	if got := connect.CodeOf(api.Internal(left, "list jobs", context.Canceled)); got != connect.CodeCanceled {
		t.Errorf("code = %v, want canceled", got)
	}
	if got := connect.CodeOf(api.Internal(t.Context(), "list jobs", context.Canceled)); got != connect.CodeInternal {
		t.Errorf("code = %v, want internal", got)
	}
}
