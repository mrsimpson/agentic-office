package agentrunner

// The sandbox of the harness (dec-agent-sandbox). The runner starts the harness inside the tool
// nono, which the office does not ship. The runner names one version of nono and checks for it
// before it starts anything.

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// The values of Options.Sandbox.
const (
	// SandboxNono starts the harness in a nono sandbox.
	SandboxNono = "nono"
	// SandboxOff starts the harness without a sandbox, with the rights of the user.
	SandboxOff = "off"
)

// NonoVersion is the one version of nono that the runner works with. The options and the policy
// format of nono change between versions (risk-sandbox-tool-drift), so the runner accepts exactly
// this one.
const NonoVersion = "0.82.0"

// nonoRelease is the page where a user downloads the release NonoVersion.
const nonoRelease = "https://github.com/nolabs-ai/nono/releases/tag/v" + NonoVersion

// nonoTimeout ends the question of nono for its version.
const nonoTimeout = 10 * time.Second

var versionNumber = regexp.MustCompile(`\d+\.\d+\.\d+[0-9A-Za-z.+-]*`)

// requireSandbox checks that the sandbox that was asked for is usable. With SandboxOff there is
// nothing to check. With SandboxNono it needs the program nono in the path, in exactly the version
// NonoVersion; the error then says what is wrong and what to do, in words that an agent who
// operates the office can act on. It returns the path of nono. Any other value is an error: the
// runner never starts a harness without a sandbox by mistake.
func requireSandbox(ctx context.Context, sandbox string) (string, error) {
	switch sandbox {
	case SandboxOff:
		return "", nil
	case SandboxNono:
	default:
		return "", fmt.Errorf("unknown sandbox %q: use %q or %q", sandbox, SandboxNono, SandboxOff)
	}
	path, err := exec.LookPath("nono")
	if err != nil {
		return "", sandboxError("nono is not installed (no program named nono in the PATH)")
	}
	ctx, cancel := context.WithTimeout(ctx, nonoTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", sandboxError(fmt.Sprintf("%s --version failed: %v", path, err))
		}
		return "", sandboxError(fmt.Sprintf("cannot run %s --version: %v", path, err))
	}
	have := versionNumber.FindString(string(out))
	switch {
	case have == "":
		return "", sandboxError(fmt.Sprintf("%s --version gave no version number: %q", path, strings.TrimSpace(string(out))))
	case have != NonoVersion:
		return "", sandboxError(fmt.Sprintf("nono %s is installed (%s)", have, path))
	}
	return path, nil
}

// CheckSandbox checks that the sandbox that was asked for is usable (see requireSandbox). The
// commands of the agent runner call it first.
func CheckSandbox(ctx context.Context, sandbox string) error {
	_, err := requireSandbox(ctx, sandbox)
	return err
}

// sandboxError is the error for a sandbox that cannot be used. problem says what is wrong.
func sandboxError(problem string) error {
	return fmt.Errorf("the sandbox needs nono %s, but %s.\n"+
		"Install nono %s from %s, then run this command again.\n"+
		"Do not turn the sandbox off on your own: that is the decision of the user, who can give --sandbox off or set agent.sandbox: off.",
		NonoVersion, problem, NonoVersion, nonoRelease)
}
