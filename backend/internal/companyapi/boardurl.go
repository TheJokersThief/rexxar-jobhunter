package companyapi

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

var (
	errBoardURL = errors.New("enter a Greenhouse, Lever, Ashby, Personio, Workable, SmartRecruiters or Teamtailor " +
		"job board address such as https://boards.greenhouse.io/acme, https://jobs.lever.co/acme, " +
		"https://jobs.ashbyhq.com/acme, https://acme.jobs.personio.de, https://apply.workable.com/acme" +
		", https://jobs.smartrecruiters.com/acme, https://acme.teamtailor.com, https://careers.acme.com/jobs or the sitemap of a careers site such as " +
		"https://careers.acme.com/sitemap.xml")

	errWorkday = errors.New("the server cannot read a Workday address, because Workday blocks automated access. " +
		"Give the sitemap address of the company's own careers site instead, such as " +
		"https://careers.acme.com/sitemap.xml")

	errBoardSlug = errors.New("choose an ATS and enter the slug of its job board, such as acme, " +
		"or give an address, not both")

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

	if ats.WorkdayHost(host) {
		return boardRef{}, errWorkday
	}
	if board, ok := careersBoard(u, host, path); ok {
		return board, nil
	}
	if board, ok := teamtailorBoard(host, path); ok {
		return board, nil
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

// A Teamtailor career site is on a subdomain of teamtailor.com or on the
// Company's own domain. Only the path shows the second kind.
var teamtailorPage = regexp.MustCompile(`^(?:/[a-z]{2}(?:-[A-Z]{2})?)?/jobs(?:\.rss|\.json|/[0-9]+(?:-[A-Za-z0-9_%-]*)?)?$`)

// The hosts of the other systems, which are never a career site of Teamtailor.
var otherBoards = []string{"greenhouse.io", "lever.co", "ashbyhq.com", "personio.de", "personio.com", "workable.com", "smartrecruiters.com"}

func otherBoard(host string) bool {
	return slices.ContainsFunc(otherBoards, func(other string) bool {
		return host == other || strings.HasSuffix(host, "."+other)
	})
}

// careersBoard reads the address of the sitemap of a company's own careers
// site. A query would be lost, so an address with one is refused.
func careersBoard(u *url.URL, host, path string) (boardRef, bool) {
	if otherBoard(host) || u.RawQuery != "" || !strings.HasSuffix(path, ".xml") {
		return boardRef{}, false
	}
	return newBoard(store.Careers, host+path, false)
}

func teamtailorBoard(host, path string) (boardRef, bool) {
	if otherBoard(host) {
		return boardRef{}, false
	}
	own := strings.HasSuffix(host, ".teamtailor.com")
	if !teamtailorPage.MatchString(path) && (!own || path != "") {
		return boardRef{}, false
	}
	return newBoard(store.Teamtailor, host, false)
}

// parseBoardSlug reads a board that the user typed as a kind and a slug.
func parseBoardSlug(kind store.ATSKind, slug string) (boardRef, error) {
	token, eu := strings.TrimSpace(slug), false
	if kind == store.Lever {
		token, eu = strings.CutPrefix(token, ats.LeverEUPrefix)
	}
	// For these kinds the slug has the host that the server connects to.
	host, _, _ := strings.Cut(token, "/")
	if (kind == store.Careers || kind == store.Teamtailor) && ats.WorkdayHost(strings.ToLower(host)) {
		return boardRef{}, errWorkday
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
	case store.Teamtailor:
		// The slug is the host name of the career site.
		token, valid = strings.ToLower(token), ats.CareerSite
	case store.Careers:
		// The host ignores case, but the path does not.
		host, path, _ := strings.Cut(token, "/")
		token, valid = strings.ToLower(host)+"/"+path, ats.CareersSlug
	}
	if !valid(token) {
		return boardRef{}, false
	}
	board := boardRef{kind: kind, slug: token, name: token}
	switch {
	case kind == store.Teamtailor:
		board.name = strings.TrimSuffix(token, ".teamtailor.com")
	case kind == store.Careers:
		board.name = careersName(token)
	case kind == store.Ashby:
		// Ashby ignores case, so one board must not make two Companies.
		board.slug = strings.ToLower(token)
	case eu:
		board.slug = ats.LeverEUPrefix + token
	}
	return board, true
}

// careersName takes the company's name from the host of a careers site:
// "careers.acme.com" gives "acme".
func careersName(slug string) string {
	name, _, _ := strings.Cut(slug, "/")
	for _, prefix := range []string{"careers.", "jobs.", "www."} {
		// A host such as "jobs.com" keeps its first label.
		if rest, ok := strings.CutPrefix(name, prefix); ok && strings.Contains(rest, ".") {
			name = rest
			break
		}
	}
	return name[:strings.LastIndexByte(name, '.')]
}
