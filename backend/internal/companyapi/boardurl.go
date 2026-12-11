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
	errBoardURL = errors.New("enter a Greenhouse, Lever, Ashby, Personio, Workable, SmartRecruiters or " +
		"Workday job board address such as https://boards.greenhouse.io/acme, https://jobs.lever.co/acme, " +
		"https://jobs.ashbyhq.com/acme, https://acme.jobs.personio.de, https://apply.workable.com/acme, " +
		"https://jobs.smartrecruiters.com/acme or https://acme.wd5.myworkdayjobs.com/Careers")

	errBoardSlug = errors.New("choose an ATS and enter the slug of its job board, such as acme, " +
		"or give an address, not both")

	// The characters leave no room for a path separator or a dot segment.
	boardToken = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	// An Ashby name may also have single dots and spaces inside it. It cannot
	// start or end with one, or have two together, so it is never a dot segment.
	ashbyName = regexp.MustCompile(`^[A-Za-z0-9_-]+(?:[ .][A-Za-z0-9_-]+)*$`)
	// The language part of a Workday address, such as en-US.
	locale = regexp.MustCompile(`^[a-z]{2}-[A-Z]{2}$`)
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

	// Personio gives each company a subdomain, so the host names the board.
	host := strings.ToLower(u.Host)
	for _, suffix := range []string{".jobs.personio.de", ".jobs.personio.com"} {
		if slug, ok := strings.CutSuffix(host, suffix); ok {
			board, ok := newBoard(store.Personio, slug, false)
			if !ok || (path != "" && path != "/xml") {
				return boardRef{}, errBoardURL
			}
			return board, nil
		}
	}

	if name, ok := strings.CutSuffix(host, ".myworkdayjobs.com"); ok {
		return parseWorkdayURL(name, path)
	}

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
	case "apply.workable.com":
		kind, prefix = store.Workable, "/"
		if rest, ok := strings.CutPrefix(path, "/api/v1/widget/accounts/"); ok {
			path = "/" + rest
		}
	case "jobs.smartrecruiters.com", "careers.smartrecruiters.com":
		kind, prefix = store.SmartRecruiters, "/"
	case "api.smartrecruiters.com":
		kind, prefix = store.SmartRecruiters, "/v1/companies/"
		path = strings.TrimSuffix(path, "/postings")
	default:
		return boardRef{}, errBoardURL
	}
	token, ok := strings.CutPrefix(path, prefix)
	if !ok {
		return boardRef{}, errBoardURL
	}

	if kind == store.Ashby {
		if token, err = url.PathUnescape(token); err != nil {
			return boardRef{}, errBoardURL
		}
	}
	board, ok := newBoard(kind, token, kind == store.Lever && strings.Contains(u.Host, ".eu."))
	if !ok {
		return boardRef{}, errBoardURL
	}
	return board, nil
}

// parseWorkdayURL reads the address of a careers site. name is the host without
// its domain, such as "acme.wd5".
func parseWorkdayURL(name, path string) (boardRef, error) {
	tenant, host, _ := strings.Cut(name, ".")
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) == 2 && locale.MatchString(parts[0]) {
		parts = parts[1:]
	}
	if len(parts) == 1 && !locale.MatchString(parts[0]) {
		if board, ok := newBoard(store.Workday, tenant+"/"+host+"/"+parts[0], false); ok {
			return board, nil
		}
	}
	return boardRef{}, errBoardURL
}

// parseBoardSlug reads a board that the user typed as a kind and a slug.
func parseBoardSlug(kind store.ATSKind, slug string) (boardRef, error) {
	token, eu := strings.TrimSpace(slug), false
	if kind == store.Lever {
		token, eu = strings.CutPrefix(token, ats.LeverEUPrefix)
	}
	board, ok := newBoard(kind, token, eu)
	if kind == "" || !ok {
		return boardRef{}, errBoardSlug
	}
	return board, nil
}

// newBoard checks the board's own name. It is the only part of the input that
// reaches an address that the server fetches.
func newBoard(kind store.ATSKind, token string, eu bool) (boardRef, bool) {
	valid := boardToken.MatchString
	switch kind {
	case store.Ashby:
		valid = ashbyName.MatchString
	case store.Personio:
		// The slug is a part of a host name, which ignores case.
		token, valid = strings.ToLower(token), ats.PersonioSlug
	case store.Workable, store.SmartRecruiters:
		// Both ignore case, so one board must not make two Companies.
		token, valid = strings.ToLower(token), ats.AccountSlug
	case store.Workday:
		// The tenant and the host are parts of a host name. The site is a path.
		if parts := strings.Split(token, "/"); len(parts) == 3 {
			token = strings.ToLower(parts[0]) + "/" + strings.ToLower(parts[1]) + "/" + parts[2]
		}
		valid = func(s string) bool { _, ok := ats.ParseWorkdaySlug(s); return ok }
	}
	if !valid(token) {
		return boardRef{}, false
	}
	board := boardRef{kind: kind, slug: token, name: token}
	switch {
	case kind == store.Workday:
		board.name, _, _ = strings.Cut(token, "/")
	case kind == store.Ashby:
		// Ashby ignores case, so one board must not make two Companies.
		board.slug = strings.ToLower(token)
	case eu:
		board.slug = ats.LeverEUPrefix + token
	}
	return board, true
}
