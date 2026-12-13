package ats

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"syscall"
)

// A career site can be on any domain, so the user chooses the host that the
// server connects to. These limits keep that choice on the public internet.

var (
	// At least two DNS labels in lower case. The last one starts with a letter,
	// which leaves out every way to write an IP address.
	careerSiteHost = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

	errPrivateAddress = errors.New("ats: the address is not public")
	errRedirect       = errors.New("ats: unsafe redirect")

	// The ranges of global unicast that do not lead to a public host.
	// https://www.iana.org/assignments/iana-ipv4-special-registry
	specialRanges = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("2001::/23"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("2002::/16"),
	}
	// All public IPv6 addresses are in this range.
	publicIPv6 = netip.MustParsePrefix("2000::/3")

	guardedTransport = newGuardedTransport()
)

// CareerSite says that host can be the address of a career site.
func CareerSite(host string) bool {
	if len(host) > 253 || !careerSiteHost.MatchString(host) {
		return false
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".home.arpa"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}

func publicAddress(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || (a.Is6() && !publicIPv6.Contains(a)) {
		return false
	}
	for _, p := range specialRanges {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

func newGuardedTransport() *http.Transport {
	dialer := &net.Dialer{
		Timeout: defaultTimeout,
		// Control runs after the name is resolved and before the connection, for
		// each address, so a second DNS answer cannot pass the check.
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !publicAddress(ap.Addr()) {
				return fmt.Errorf("%w: %s", errPrivateAddress, address)
			}
			return nil
		},
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	// A proxy would make the connection itself, past the check.
	t.Proxy = nil
	t.DialContext = dialer.DialContext
	return t
}

// careerSiteGet is get for a host that the user chose.
func (c *Client) careerSiteGet(ctx context.Context, target string) ([]byte, error) {
	return c.careerSiteDo(ctx, target, func(req *http.Request, via []*http.Request) error {
		// A Host with a port or an IP address is not a career site.
		if len(via) >= 5 || req.URL.Scheme != "https" || req.URL.User != nil || !CareerSite(strings.ToLower(req.URL.Host)) {
			return errRedirect
		}
		return nil
	})
}

// careerSiteDo connects to a host that the user chose. The caller says which
// redirects to follow.
func (c *Client) careerSiteDo(
	ctx context.Context, target string, redirect func(*http.Request, []*http.Request) error,
) ([]byte, error) {
	transport := c.CareerSiteTransport
	if transport == nil {
		transport = guardedTransport
	}
	return c.getWith(ctx, &http.Client{Transport: transport, Timeout: defaultTimeout, CheckRedirect: redirect}, target)
}
