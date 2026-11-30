//go:build fakerelease

package cli

import "os"

// This file replaces terminal.go in the build with the tag fakerelease, the build of the contract
// tests of the update (see client/update/config_fake.go). A test has no terminal, but the hint and
// the question of "office update" appear only on one. With OFFICE_FAKE_TERMINAL=1 this build
// takes every file for a terminal. The default build has no such hook.

func isTerminal(f *os.File) bool { return os.Getenv("OFFICE_FAKE_TERMINAL") == "1" }
