package ats

import (
	"errors"
	"regexp"
	"strings"
)

// ErrBlocked says that a careers site refuses the server. The server never
// works around a refusal.
var ErrBlocked = errors.New("ats: the site does not allow automated access")

// The characters leave no room for a query, a fragment or an escape.
var careersPath = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*\.xml$`)

// WorkdayHost says that host is a site that Workday runs for a company. Workday
// blocks automated access.
func WorkdayHost(host string) bool {
	for _, domain := range []string{"myworkdayjobs.com", "myworkdaysite.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

// CareersSlug says that slug can name the sitemap of a company's own careers
// site: a host and a path to an XML file, without a scheme or a query.
func CareersSlug(slug string) bool {
	i := strings.IndexByte(slug, '/')
	if i < 0 {
		return false
	}
	host, path := slug[:i], slug[i:]
	return CareerSite(host) && !WorkdayHost(host) && careersPath.MatchString(path) &&
		!strings.Contains(path, "..") && !strings.Contains(path, "//")
}
