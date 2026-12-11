package normalize_test

import (
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
)

func TestTeamtailor(t *testing.T) {
	n, err := normalize.Teamtailor([]byte(`<item><title>Go Engineer</title>
		<description>&lt;p&gt;Write Go.&lt;/p&gt;</description><pubDate>Thu, 10 Dec 2026 14:11:00 +0100</pubDate>
		<remoteStatus>fully</remoteStatus><tt:locations>
		<tt:location><tt:name>Remote Europe</tt:name><tt:city>Warsaw</tt:city><tt:country>Poland</tt:country></tt:location>
		<tt:location><tt:name>USA</tt:name><tt:city/><tt:country/></tt:location>
		</tt:locations><tt:department>Engineering</tt:department></item>`))
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "Go Engineer" || n.Department != "Engineering" || n.EmploymentType != "unknown" || n.Description != "Write Go." ||
		rawLocations(n) != "Warsaw, Poland; USA" || len(n.Candidates) != 1 || n.Candidates[0].Value != "remote" ||
		n.BoardCreatedAt == nil || !n.BoardCreatedAt.Equal(time.Date(2026, 12, 10, 13, 11, 0, 0, time.UTC)) {
		t.Errorf("job = %+v", n)
	}
	n, err = normalize.Teamtailor([]byte(`<item><title>X</title><remoteStatus>none</remoteStatus></item>`))
	if err != nil || len(n.Candidates) != 0 {
		t.Errorf("none: %+v, %v", n.Candidates, err)
	}
}
