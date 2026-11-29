//go:build e2e

package e2e

import (
	"testing"
	"time"
)

// slow marks a test that waits in real time on purpose: it plays long recordings, cuts the
// network for seconds or writes the archive slowly. The quick run ("make e2e", which runs
// "go test -short") skips it; "make e2e-all" and the CI run it.
func slow(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("slow: waits in real time on purpose; run it with make e2e-all")
	}
}

// patience is how long a test waits for an event before it fails. The wait ends as soon as the
// event happens, so the bound costs nothing when all is well; a short one makes a test fail on a
// busy machine.
const patience = 2 * time.Minute
