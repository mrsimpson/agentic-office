package cli

import (
	"os"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// realTerminal reports whether f is a terminal, in every build.
func realTerminal(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

// inForeground reports whether this process runs in the foreground of the terminal f. A process in
// the background is stopped when it changes the mode of the terminal.
func inForeground(f *os.File) bool {
	pgrp, err := unix.IoctlGetInt(int(f.Fd()), unix.TIOCGPGRP)
	return err == nil && pgrp == unix.Getpgrp()
}
