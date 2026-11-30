package cli

// The command that updates the client (dec-client-update) and the hint that a newer release
// exists. The work lies in the building block Client updater (client/update); this file asks the
// user and connects it to the command line.

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrsimpson/agentic-office/client/update/control"
)

// NewUpdater creates the client updater (if-update). The wiring of the participant client
// (client/) sets it.
var NewUpdater control.New

// noUpdateCheckEnv switches the hint off when it is set to a non-empty value.
const noUpdateCheckEnv = "OFFICE_NO_UPDATE_CHECK"

// updater creates the client updater. cached gives it the file of the hint.
func (e *env) updater(cached bool) (control.Updater, error) {
	if NewUpdater == nil {
		return nil, errors.New("no client updater: the wiring of the participant client sets cli.NewUpdater")
	}
	o := control.Options{Current: Version, Logf: func(format string, args ...any) {
		e.progress(fmt.Sprintf(format, args...))
	}}
	if cached {
		o.CacheFile = updateCacheFile()
	}
	return NewUpdater(o), nil
}

// updateCacheFile is the file in which the hint keeps its last check, or "" if the computer has no
// cache directory.
func updateCacheFile() string {
	d, err := os.UserCacheDir()
	if err != nil || d == "" {
		return ""
	}
	return filepath.Join(d, "agentic-office", "update-check.json")
}

func cmdUpdate(e *env, fs *flag.FlagSet) func([]string) error {
	check := fs.Bool("check", false, "only look for a newer release and say what an update would do; change nothing")
	yes := fs.Bool("yes", false, "install without asking")
	version := fs.String("version", "", "install this release `tag` (for example v1.2.3), also an older one; default: the latest")
	force := fs.Bool("force", false, "replace a client that is no release build (\"dev\" or a Git description)")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		u, err := e.updater(false)
		if err != nil {
			return err
		}
		plan, err := u.Plan(e.ctx, control.PlanOptions{Version: *version})
		if err != nil {
			return updateError(err, *version)
		}
		switch plan.Action {
		case control.ActionCurrent:
			e.done(updateJSON(plan, false, false), "office %s is the latest release.\n", plan.Current)
			return nil
		case control.ActionAhead:
			e.done(updateJSON(plan, false, false), "office %s is newer than the latest release (%s). Nothing to do.\n"+
				"To go back, name the release: office update --version %s\n", plan.Current, plan.Target, plan.Target)
			return nil
		}
		if *check {
			e.done(updateJSON(plan, true, false), "%s", describePlan(plan))
			return nil
		}
		if !plan.CurrentIsRelease && !*force {
			return fmt.Errorf("%w (%q): an update would replace a binary that you built yourself; use --force if you mean it",
				control.ErrNotRelease, plan.Current)
		}
		if !*yes {
			if !e.canAsk() {
				return usagef("an update needs your answer: run it in a terminal, or add --yes")
			}
			fmt.Fprint(e.stderr, describePlan(plan))
			fmt.Fprint(e.stderr, "Install it? [y/N] ")
			answer, _ := bufio.NewReader(e.stdin).ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
				return errors.New("not confirmed; nothing was changed")
			}
		}
		res, err := u.Apply(e.ctx, plan, control.ApplyOptions{Force: *force})
		if err != nil {
			return updateError(err, *version)
		}
		j := updateJSON(plan, true, true)
		j["previous"] = res.Previous
		e.done(j, "Updated %s from %s to %s.\nThe old version is kept as %s; copy it back to go back.\n",
			res.Executable, plan.Current, res.Installed, res.Previous)
		return nil
	}
}

// describePlan tells what an update would do, before anything changes.
func describePlan(p control.Plan) string {
	verb := "Update"
	if p.Action == control.ActionDowngrade {
		verb = "Go back"
	}
	return fmt.Sprintf("%s the client %s\n  from     %s\n  to       %s\n  archive  %s\n  SHA-256  %s (from the signed manifest of the release)\n  notes    %s\n",
		verb, p.Executable, p.Current, p.Target, p.Asset, p.SHA256, p.NotesURL)
}

func updateJSON(p control.Plan, available, installed bool) map[string]any {
	return map[string]any{"current": p.Current, "target": p.Target, "action": p.Action, "updateAvailable": available,
		"installed": installed, "asset": p.Asset, "sha256": p.SHA256, "notes": p.NotesURL, "executable": p.Executable}
}

// updateError adds to an error of the updater what the user can do about it.
func updateError(err error, version string) error {
	switch {
	case errors.Is(err, control.ErrNoKeys):
		return fmt.Errorf("%w: this build cannot check a release, so it installs none; install the release by hand "+
			"(see \"Get the software\" in the how-to guides)", err)
	case errors.Is(err, control.ErrNoRelease):
		return fmt.Errorf("%w: releases made before releases were signed cannot be installed with this command; "+
			"install by hand once (see \"Get the software\" in the how-to guides). %v", control.ErrNoRelease, err)
	case errors.Is(err, control.ErrBadSignature):
		return fmt.Errorf("%w: nothing was installed. Do not install this release; tell the maintainers", err)
	case errors.Is(err, control.ErrBadTag):
		return usagef("--version %q: %v", version, err)
	}
	return err
}

// canAsk reports whether a person can answer: stdin and stderr are terminals.
func (e *env) canAsk() bool {
	in, ok := e.stdin.(*os.File)
	return ok && isTerminal(in) && e.interactive()
}

// noHint lists the commands that never show the hint: they run long, are read by a program, are
// started by Git, or are the update itself.
var noHint = map[string]bool{"update": true, "mcp": true, "agent run": true, "replicator run": true, "meeting join": true,
	"meeting events": true, "meeting view": true, "sync follow": true, "sync credential": true}

// hintWait is how long a command that has ended waits for the answer of a check that is running.
const hintWait = time.Second

// startHint starts the check for a newer release in the background and returns the function that
// prints the hint after the command. It prints nothing, and starts nothing, unless a person sees
// stderr, the output is no JSON, the command is a short one, the build is a release and the
// variable OFFICE_NO_UPDATE_CHECK is not set.
func (e *env) startHint(name string) func() {
	if noHint[name] || e.json || os.Getenv(noUpdateCheckEnv) != "" || !e.interactive() || NewUpdater == nil {
		return func() {}
	}
	u, err := e.updater(true)
	if err != nil {
		return func() {}
	}
	found := make(chan string, 1)
	ctx, cancel := context.WithCancel(e.ctx)
	go func() { found <- u.Hint(ctx) }()
	return func() {
		defer cancel()
		select {
		case tag := <-found:
			if tag != "" {
				fmt.Fprintf(e.stderr, "\noffice %s is available (you run %s). Run \"office update\" to see what changes.\n"+
					"Set %s=1 to stop this check.\n", tag, Version, noUpdateCheckEnv)
			}
		case <-time.After(hintWait):
		}
	}
}
