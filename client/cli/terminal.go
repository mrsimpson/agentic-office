//go:build !fakerelease

package cli

import (
	"os"

	"golang.org/x/term"
)

// isTerminal reports whether f is a terminal.
func isTerminal(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

// atTerminal reports whether a person can use f as a terminal now: f is a terminal and this
// process runs in its foreground. A job in the background of a shell must not take the terminal.
func atTerminal(f *os.File) bool { return realTerminal(f) && inForeground(f) }
