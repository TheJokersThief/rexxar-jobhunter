package system_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"

	systemv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/system/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/system/v1/systemv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/system"
)

func TestGetStatus(t *testing.T) {
	tests := []struct {
		name       string
		closeDB    bool
		wantUp     bool
		wantSchema int64
	}{
		{name: "database up", wantUp: true, wantSchema: 11},
		{name: "database down", closeDB: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			t.Cleanup(func() { _ = db.Close() })

			mux := http.NewServeMux()
			mux.Handle(system.Handler("v-test", db))
			server := httptest.NewServer(mux)
			t.Cleanup(server.Close)

			if tt.closeDB {
				if err := db.Close(); err != nil {
					t.Fatalf("Close: %v", err)
				}
			}

			client := systemv1connect.NewSystemServiceClient(server.Client(), server.URL)
			res, err := client.GetStatus(t.Context(), connect.NewRequest(&systemv1.GetStatusRequest{}))
			if err != nil {
				t.Fatalf("GetStatus: %v", err)
			}

			got := res.Msg
			if got.GetVersion() != "v-test" {
				t.Errorf("version = %q, want %q", got.GetVersion(), "v-test")
			}
			if got.GetDatabaseReachable() != tt.wantUp {
				t.Errorf("database reachable = %t, want %t", got.GetDatabaseReachable(), tt.wantUp)
			}
			if got.GetSchemaVersion() != tt.wantSchema {
				t.Errorf("schema version = %d, want %d", got.GetSchemaVersion(), tt.wantSchema)
			}
		})
	}
}

func TestGetStatusQueue(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mux := http.NewServeMux()
	mux.Handle(system.Handler("v-test", db))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := systemv1connect.NewSystemServiceClient(server.Client(), server.URL)
	status := func() *systemv1.GetStatusResponse {
		t.Helper()
		res, err := client.GetStatus(t.Context(), connect.NewRequest(&systemv1.GetStatusRequest{}))
		if err != nil {
			t.Fatalf("GetStatus: %v", err)
		}
		return res.Msg
	}
	if got := status(); got.GetQueueDepth() != 0 || got.GetDeadItemCount() != 0 || got.LastPollTime != nil {
		t.Errorf("empty status = %v", got)
	}

	c, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "a", ATSKind: store.Greenhouse, Slug: "a"})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := db.RecordPoll(t.Context(), c.ID, at, 1, ""); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"x", "y"} {
		if _, err := db.Enqueue(t.Context(), "poll", "{}", key, at, at); err != nil {
			t.Fatal(err)
		}
	}
	got := status()
	if got.GetQueueDepth() != 2 || got.GetDeadItemCount() != 0 || !got.GetLastPollTime().AsTime().Equal(at) {
		t.Errorf("status = %v", got)
	}
}
