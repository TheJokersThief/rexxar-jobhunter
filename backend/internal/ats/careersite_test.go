package ats

import (
	"errors"
	"net/netip"
	"testing"
)

func TestPublicAddress(t *testing.T) {
	for _, a := range []string{"151.101.3.52", "1.1.1.1", "2606:4700:4700::1111"} {
		if !publicAddress(netip.MustParseAddr(a)) {
			t.Errorf("%s refused", a)
		}
	}
	for _, a := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "0.1.2.3",
		"198.18.0.1", "224.0.0.1", "240.0.0.1", "255.255.255.255", "::", "::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1",
		"fe80::1", "fec0::1", "fc00::1", "fd00:ec2::254", "ff02::1", "64:ff9b::a00:1", "2002:a00:1::", "2001:db8::1", "2001::1",
	} {
		if publicAddress(netip.MustParseAddr(a)) {
			t.Errorf("%s accepted", a)
		}
	}
}

// The check is on the address that is dialled, so a public name that resolves
// to a private address is refused too.
func TestCareerSiteTransportRefusesPrivateDials(t *testing.T) {
	c := &Client{}
	for _, target := range []string{"https://127.0.0.1/jobs.rss", "https://localhost/jobs.rss", "https://[::1]/jobs.rss"} {
		if _, err := c.careerSiteGet(t.Context(), target); !errors.Is(err, errPrivateAddress) {
			t.Errorf("%s: %v", target, err)
		}
	}
}
