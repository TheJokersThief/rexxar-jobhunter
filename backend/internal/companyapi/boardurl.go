package companyapi

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var (
	errBoardURL = errors.New("enter a Greenhouse job board address such as https://boards.greenhouse.io/acme; " +
		"other job board systems are not supported yet")

	// The characters leave no room for a path separator or a dot segment.
	boardToken = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// greenhouseToken reads the board token from a pasted address. The address
// itself is never fetched.
func greenhouseToken(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil {
		return "", errBoardURL
	}
	// The escaped path keeps an encoded "/" from looking like a separator.
	path := strings.TrimSuffix(u.EscapedPath(), "/")
	var token string
	switch u.Host {
	case "boards.greenhouse.io", "job-boards.greenhouse.io":
		token = strings.TrimPrefix(path, "/")
	case "boards-api.greenhouse.io":
		rest, ok := strings.CutPrefix(path, "/v1/boards/")
		if !ok {
			return "", errBoardURL
		}
		token = strings.TrimSuffix(rest, "/jobs")
	default:
		return "", errBoardURL
	}
	if !boardToken.MatchString(token) {
		return "", errBoardURL
	}
	return token, nil
}
