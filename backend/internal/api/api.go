// Package api holds what the Connect services share: errors, paging and request
// limits.
package api

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"regexp"
	"strconv"
	"time"

	"connectrpc.com/otelconnect"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
	// A Rule Set that a person writes in a form is far smaller than this.
	maxRequestBytes = 64 << 10
	maxErrorRunes   = 500
)

// Options are what every service has: a cap on the size of a request, and
// traces and metrics of the calls.
func Options() connect.HandlerOption {
	options := []connect.HandlerOption{connect.WithReadMaxBytes(maxRequestBytes)}
	// The only errors are of instruments that cannot be made.
	if observe, err := otelconnect.NewInterceptor(); err == nil {
		options = append(options, connect.WithInterceptors(observe))
	}
	return connect.WithHandlerOptions(options...)
}

// Internal logs the cause and keeps it from the caller.
func Internal(ctx context.Context, doing string, err error) error {
	// A caller that leaves, such as a closed page, is not a fault of the server.
	if errors.Is(err, context.Canceled) && errors.Is(ctx.Err(), context.Canceled) {
		return connect.NewError(connect.CodeCanceled, context.Canceled)
	}
	slog.ErrorContext(ctx, doing, "error", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

// Invalid is an invalid_argument error that the caller can read.
func Invalid(message string) error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New(message))
}

// NotFound is a not_found error that the caller can read.
func NotFound(message string) error {
	return connect.NewError(connect.CodeNotFound, errors.New(message))
}

// CheckID rejects a value that no row can have as its id.
func CheckID(field string, id int64) error {
	if id <= 0 {
		return Invalid(field + " must be positive")
	}
	return nil
}

// PageSize returns the page size to use: 50 for zero, and at most 200.
func PageSize(size int32) (int, error) {
	switch {
	case size < 0:
		return 0, Invalid("page_size must not be negative")
	case size == 0:
		return defaultPageSize, nil
	}
	return min(int(size), maxPageSize), nil
}

// PageToken encodes the position where the next page starts.
func PageToken(position int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(position, 10)))
}

// ParsePageToken returns the position of a token. An empty token is zero.
func ParsePageToken(token string) (int64, error) {
	if token == "" {
		return 0, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err == nil {
		var position int64
		if position, err = strconv.ParseInt(string(b), 10, 64); err == nil && position >= 0 {
			return position, nil
		}
	}
	return 0, Invalid("page_token is not valid")
}

// Timestamp converts an optional time.
func Timestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

// What a stored error text must not show: credentials, query strings, the
// addresses of this machine and its resolver, and local file paths. The rest
// says why the work failed.
var redactions = []struct {
	find    *regexp.Regexp
	replace string
}{
	{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s"']+@`), "$1"},
	{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^\s"'?]*)\?[^\s"']*`), "$1"},
	{regexp.MustCompile(`(?i)\b(bearer\s+|(?:api[_-]?key|access[_-]?token|token|secret|password)[=:]\s*)[^\s"'&]+`), "$1[redacted]"},
	// "read tcp 192.168.1.5:50123->1.2.3.4:443" and "lookup host on 192.168.1.1:53"
	{regexp.MustCompile(`(?:\d{1,3}(?:\.\d{1,3}){3}|\[[^\]\s]+\]):\d+->`), ""},
	{regexp.MustCompile(` on (?:\d{1,3}(?:\.\d{1,3}){3}|\[[^\]\s]+\]):\d+`), ""},
	{regexp.MustCompile(`(^|[\s"'=(])(?:/(?:Users|home|root|var|private|tmp|etc|opt|Volumes|data)/|[A-Za-z]:\\)[^\s"':)]*`), "${1}[path]"},
}

// ErrorText makes a stored error text fit to send: it removes what is sensitive,
// then shortens the text, which can hold a whole response body.
func ErrorText(text string) string {
	for _, r := range redactions {
		text = r.find.ReplaceAllString(text, r.replace)
	}
	runes := []rune(text)
	if len(runes) <= maxErrorRunes {
		return text
	}
	return string(runes[:maxErrorRunes])
}
