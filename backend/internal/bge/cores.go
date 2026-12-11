package bge

import (
	"fmt"

	"github.com/gomlx/compute"
	"github.com/gomlx/compute/gobackend"
)

// cores is the most processor cores that one inference uses, so that a long
// backlog does not take over the computer.
const cores = 3

// hugot makes its backend from the name alone, so the cap goes into the
// constructor of that name. A GOMAXPROCS below the cap still applies, and the
// rest of the server keeps all cores.
func init() {
	compute.Register(gobackend.BackendName, func(config string) (compute.Backend, error) {
		return gobackend.New(fmt.Sprintf("parallelism=%d,%s", cores, config))
	})
}
