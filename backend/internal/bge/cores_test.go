package bge

import (
	"strings"
	"testing"

	"github.com/gomlx/compute"
	"github.com/gomlx/compute/gobackend"
)

// hugot asks for the backend by its name only, and that must give the cap.
func TestTheBackendHasTheCoreCap(t *testing.T) {
	backend, err := compute.NewWithConfig(gobackend.BackendName)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Finalize()
	if got := backend.Description(); !strings.Contains(got, "parallelism=3") {
		t.Errorf("backend = %q", got)
	}
}
