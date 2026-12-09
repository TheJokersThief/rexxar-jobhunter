package companyapi

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

var (
	errBoardURL = errors.New("enter a Greenhouse, Lever or Ashby job board address such as " +
		"https://boards.greenhouse.io/acme, https://jobs.lever.co/acme or https://jobs.ashbyhq.com/acme")

	// The characters leave no room for a path separator or a dot segment.
	boardToken = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	// An Ashby name may also have single dots and spaces inside it. It cannot
	// start or end with one, or have two together, so it is never a dot segment.
	ashbyName = regexp.MustCompile(`^[A-Za-z0-9_-]+(?:[ .][A-Za-z0-9_-]+)*$`)
)

type boardRef struct {
	kind store.ATSKind
	slug string
	// name is the Company name to use when the caller gives none.
	name string
}

// parseBoardURL reads the board from a pasted address. The address itself is
// never fetched.
func parseBoardURL(raw string) (boardRef, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil {
		return boardRef{}, errBoardURL
	}
	// The escaped path keeps an encoded "/" from looking like a separator.
	path := strings.TrimSuffix(u.EscapedPath(), "/")

	var kind store.ATSKind
	var prefix string
	switch u.Host {
	case "boards.greenhouse.io", "job-boards.greenhouse.io":
		kind, prefix = store.Greenhouse, "/"
	case "boards-api.greenhouse.io":
		kind, prefix = store.Greenhouse, "/v1/boards/"
		path = strings.TrimSuffix(path, "/jobs")
	case "jobs.lever.co", "jobs.eu.lever.co":
		kind, prefix = store.Lever, "/"
	case "api.lever.co", "api.eu.lever.co":
		kind, prefix = store.Lever, "/v0/postings/"
	case "jobs.ashbyhq.com":
		kind, prefix = store.Ashby, "/"
	case "api.ashbyhq.com":
		kind, prefix = store.Ashby, "/posting-api/job-board/"
	default:
		return boardRef{}, errBoardURL
	}
	token, ok := strings.CutPrefix(path, prefix)
	if !ok {
		return boardRef{}, errBoardURL
	}

	valid := boardToken
	if kind == store.Ashby {
		if token, err = url.PathUnescape(token); err != nil {
			return boardRef{}, errBoardURL
		}
		valid = ashbyName
	}
	if !valid.MatchString(token) {
		return boardRef{}, errBoardURL
	}

	board := boardRef{kind: kind, slug: token, name: token}
	switch {
	case kind == store.Ashby:
		// Ashby ignores case, so one board must not make two Companies.
		board.slug = strings.ToLower(token)
	case kind == store.Lever && strings.Contains(u.Host, ".eu."):
		board.slug = ats.LeverEUPrefix + token
	}
	return board, nil
}
