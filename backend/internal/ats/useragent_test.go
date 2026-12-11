package ats_test

import (
	"net/http"
	"testing"
)

func TestRequestsNameTheApp(t *testing.T) {
	var got string
	client := serve(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.UserAgent()
		_, _ = w.Write([]byte(`{"jobs":[]}`))
	})
	if _, err := client.GreenhouseJobs(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if got != "rexxar-jobhunter" {
		t.Fatalf("User-Agent %q", got)
	}
}
