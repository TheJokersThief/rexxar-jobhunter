package companyapi_test

import (
	"testing"
	"time"

	"connectrpc.com/connect"

	companyv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func newCompany(t *testing.T, db *store.Store, slug string) int64 {
	t.Helper()
	c, err := db.CreateCompany(t.Context(), store.NewCompany{Name: slug, ATSKind: store.Greenhouse, Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	return c.ID
}

// queuedPolls claims the Polls that are due at the time and counts them.
func queuedPolls(t *testing.T, db *store.Store, at time.Time) int {
	t.Helper()
	n := 0
	for {
		if _, err := db.ClaimWorkItem(t.Context(), []string{"poll"}, at, time.Hour); err != nil {
			return n
		}
		n++
	}
}

func TestPollCompany(t *testing.T) {
	client, db, _ := setup(t)
	id := newCompany(t, db, "a")
	poll := func(id int64) (int32, error) {
		res, err := client.PollCompany(t.Context(), connect.NewRequest(&companyv1.PollCompanyRequest{Id: id}))
		if err != nil {
			return 0, err
		}
		return res.Msg.GetQueued(), nil
	}

	for _, want := range []int32{1, 0} {
		if got, err := poll(id); err != nil || got != want {
			t.Fatalf("PollCompany = %d, %v; want %d", got, err, want)
		}
	}
	if got := queuedPolls(t, db, time.Now()); got != 1 {
		t.Fatalf("queued Polls = %d", got)
	}

	if err := db.SetCompanyEnabled(t.Context(), id, false); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[int64]connect.Code{
		id: connect.CodeFailedPrecondition,
		99: connect.CodeNotFound,
		0:  connect.CodeInvalidArgument,
	} {
		if _, err := poll(in); connect.CodeOf(err) != want {
			t.Errorf("PollCompany(%d) = %v, want %v", in, err, want)
		}
	}
}

func TestPollAllCompanies(t *testing.T) {
	client, db, _ := setup(t)
	var ids []int64
	for _, slug := range []string{"a", "b", "c", "off"} {
		ids = append(ids, newCompany(t, db, slug))
	}
	if err := db.SetCompanyEnabled(t.Context(), ids[3], false); err != nil {
		t.Fatal(err)
	}
	poll := func() int32 {
		t.Helper()
		res, err := client.PollAllCompanies(t.Context(), connect.NewRequest(&companyv1.PollAllCompaniesRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg.GetQueued()
	}
	start := time.Now()

	if got := poll(); got != 3 {
		t.Fatalf("PollAllCompanies = %d, want the 3 enabled", got)
	}
	if got := poll(); got != 0 {
		t.Fatalf("second PollAllCompanies = %d, want 0", got)
	}
	// The Polls are spread over three minutes.
	if got := queuedPolls(t, db, time.Now()); got != 1 {
		t.Fatalf("Polls due at once = %d, want 1", got)
	}
	if got := queuedPolls(t, db, start.Add(3*time.Minute)); got != 2 {
		t.Fatalf("Polls due later = %d, want 2", got)
	}
}
