// Package access guards the Connect services with one shared access token.
package access

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"connectrpc.com/connect"
)

// Handler sends a request that api has a route for to api, and all other
// requests to ui. When token is not empty, a request to api must send it as
// "Authorization: Bearer <token>". The ui is open, so that the browser can load
// the application and ask for the token.
func Handler(token string, api *http.ServeMux, ui http.Handler) http.Handler {
	want := sha256.Sum256([]byte(token))
	errorWriter := connect.NewErrorWriter()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := api.Handler(r); pattern == "" {
			ui.ServeHTTP(w, r)
			return
		}
		if token != "" {
			scheme, sent, _ := strings.Cut(r.Header.Get("Authorization"), " ")
			// Hashes have one length, so the time of the comparison does not
			// depend on the length of the token.
			got := sha256.Sum256([]byte(sent))
			if !strings.EqualFold(scheme, "Bearer") || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
				_ = errorWriter.Write(w, r, connect.NewError(connect.CodeUnauthenticated,
					errors.New("this server needs the access token")))
				return
			}
		}
		api.ServeHTTP(w, r)
	})
}
