package agentrunner

// The kinds of harness that the runner knows (dec-agent-harness-kinds). The agent launcher names the
// kind; the runner knows how to start it, what it needs in the sandbox, and which versions it can
// confine.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The kinds of harness.
const (
	HarnessKiro     = "kiro"
	HarnessOpencode = "opencode"
	HarnessClaude   = "claude"
)

// HarnessKinds are the kinds of harness, in the order of the help text.
var HarnessKinds = []string{HarnessKiro, HarnessOpencode, HarnessClaude}

// Harness is the harness of a run: its kind and the settings of the agent launcher for that kind
// (the file harness/<kind>.yaml in the configuration folder of the client). Only the launcher sets
// them, never the definition of a team agent.
type Harness struct {
	// Kind is HarnessKiro, HarnessOpencode or HarnessClaude.
	Kind string
	// Command is the program of the harness, by name or path. Empty: the usual name of the kind.
	Command string
	// Version is the version that the launcher expects. Empty: any version that the runner can run.
	Version string
	// Unset are environment variables that the harness does not get.
	Unset []string
	// Config is the configuration of opencode, as JSON, that the runner hands to it in the
	// environment. Empty: none.
	Config string
}

// program returns the program of the harness.
func (h Harness) program() string {
	if h.Command != "" {
		return h.Command
	}
	switch h.Kind {
	case HarnessKiro:
		return "kiro-cli"
	case HarnessOpencode:
		return "opencode"
	case HarnessClaude:
		return "claude-agent-acp"
	}
	return ""
}

// harnessTimeout ends the question of the harness for its version.
const harnessTimeout = 30 * time.Second

// loginTimeout ends the renewal of the login of Kiro.
const loginTimeout = 2 * time.Minute

// checkHarness checks the kind of the harness and its version, before the run joins or starts
// anything. sandbox is whether the harness runs in the sandbox. A kind or a version that the
// runner cannot confine is refused while the sandbox is on.
func checkHarness(ctx context.Context, h Harness, sandbox bool) error {
	switch h.Kind {
	case HarnessKiro, HarnessOpencode, HarnessClaude:
	case "":
		return errors.New("no harness: name its kind with --harness or agent.harness: " + strings.Join(HarnessKinds, ", "))
	default:
		return fmt.Errorf("unknown harness %q: the runner knows %s", h.Kind, strings.Join(HarnessKinds, ", "))
	}
	if h.Kind == HarnessClaude && sandbox {
		return errors.New("the sandbox cannot confine Claude Code yet. Choose kiro or opencode, " +
			"or let the user decide to run Claude Code without the sandbox (--sandbox off), with the rights of the user")
	}
	if h.Version == "" && h.Kind != HarnessOpencode {
		return nil
	}
	prog := h.program()
	have, err := harnessVersion(ctx, prog, h.Unset)
	if err != nil {
		return err
	}
	if h.Version != "" && have != h.Version {
		return fmt.Errorf("the harness %s is version %s, but the settings of the harness (harness/%s.yaml in the configuration folder) expect %s. "+
			"Install %s, or change the version in that file", prog, have, h.Kind, h.Version, h.Version)
	}
	if h.Kind == HarnessOpencode && sandbox && majorOf(have) != 1 {
		return fmt.Errorf("the sandbox can confine opencode 1 only, and %s is version %s: opencode 2 opens a random port on this computer, "+
			"which the sandbox cannot allow. Install opencode 1, or let the user decide to run it without the sandbox (--sandbox off)", prog, have)
	}
	return nil
}

// harnessVersion asks the program for its version, outside the sandbox, and returns the number.
func harnessVersion(ctx context.Context, prog string, unset []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, harnessTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog, "--version")
	cmd.Env = harnessEnv(unset, nil)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("ask the harness for its version (%s --version): %w", prog, err)
	}
	have := versionNumber.FindString(string(out))
	if have == "" {
		return "", fmt.Errorf("%s --version gave no version number: %q", prog, strings.TrimSpace(string(out)))
	}
	return have, nil
}

// majorOf returns the first number of a version, or -1.
func majorOf(v string) int {
	n, err := strconv.Atoi(strings.SplitN(v, ".", 2)[0])
	if err != nil {
		return -1
	}
	return n
}

// renewKiroLogin lets Kiro renew its login, outside the sandbox: in the sandbox, Kiro may read its
// login but not write it, so a login that it renews there is lost. Listing the models renews it; a
// login that has ended is an error, and the runner opens no new login.
func renewKiroLogin(ctx context.Context, h Harness, logf func(string, ...any)) error {
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	prog := h.program()
	// --no-interactive: a run in the background must not open a login of Kiro; it fails instead.
	cmd := exec.CommandContext(ctx, prog, "chat", "--no-interactive", "--list-models")
	cmd.Env = harnessEnv(h.Unset, nil)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("renew the login of Kiro (%s chat --no-interactive --list-models, outside the sandbox): %w: %s\n"+
			"Log in with %s login, then start the agent again", prog, err, strings.TrimSpace(string(out)), prog)
	}
	logf("renewed the login of Kiro (%s chat --no-interactive --list-models, outside the sandbox)", prog)
	return nil
}

// harnessEnv returns the environment of the harness: the environment of the runner without the
// variables of unset, and with the assignments of add (NAME=value), which replace a variable of
// the same name.
func harnessEnv(unset, add []string) []string {
	drop := map[string]bool{}
	for _, n := range unset {
		drop[n] = true
	}
	for _, a := range add {
		drop[envName(a)] = true
	}
	var out []string
	for _, kv := range os.Environ() {
		if !drop[envName(kv)] {
			out = append(out, kv)
		}
	}
	return append(out, add...)
}

func envName(kv string) string {
	name, _, _ := strings.Cut(kv, "=")
	return name
}

// opencodeHome is the private home of opencode in the sandbox, for the run of this process. It lies
// in the runtime directory, which the harness may write, so opencode needs no folder of the real
// home of the user. The run removes it at its end.
func opencodeHome(runtimeDir string) string {
	return filepath.Join(runtimeDir, "harness", fmt.Sprintf("opencode-%d", os.Getpid()))
}

// opencodeSandboxEnv makes the private folders of opencode and returns the variables that point
// opencode to them. opencode then reads no configuration of the user and none of the project
// either (the harness could change that for the next start).
func opencodeSandboxEnv(runtimeDir string) ([]string, error) {
	base := opencodeHome(runtimeDir)
	dirs := map[string]string{"XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "data", "XDG_STATE_HOME": "state",
		"XDG_CACHE_HOME": "cache", "OPENCODE_TEST_HOME": "home"}
	var env []string
	for _, v := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "OPENCODE_TEST_HOME"} {
		d := filepath.Join(base, dirs[v])
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, fmt.Errorf("make the private folders of opencode: %w", err)
		}
		env = append(env, v+"="+d)
	}
	return append(env, "OPENCODE_DB="+filepath.Join(base, "data", "opencode.db"), "OPENCODE_DISABLE_PROJECT_CONFIG=1"), nil
}

// freePort returns a port on this computer that is free now. opencode 1 starts its own server
// there, and the sandbox opens exactly this port.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("find a free port for the server of opencode: %w", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
