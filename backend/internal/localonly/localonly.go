// Package localonly protects a server that listens on loopback and has no
// authentication.
package localonly

import (
	"net"
	"net/http"
	"strings"
)

// Handler returns next, guarded when addr is a loopback listen address. A web
// page can point its own domain name at 127.0.0.1 (DNS rebinding), which makes
// the browser treat this server as the page's origin. Such a request still
// names that domain in Host, so only loopback names pass.
//
// Any other addr means the user chose to expose the server, so next is
// returned as it is.
func Handler(addr string, next http.Handler) http.Handler {
	if !isLoopback(addr) {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r.Host) {
			http.Error(w, "this server answers only to a loopback host name", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isLoopback reports whether hostport, with or without a port, names this
// machine only.
func isLoopback(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.TrimSuffix(strings.TrimPrefix(hostport, "["), "]")
	}
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
}
