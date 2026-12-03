package agentrunner

// The sandbox of the harness (dec-agent-sandbox). The runner starts the harness inside the tool
// nono, which the office does not ship. The runner names one version of nono and checks for it
// before it starts anything.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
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

// policy is what the sandbox lets the harness reach: the runner builds it for each run, and no
// definition of a team agent changes it (dec-team-agents). Everything else is denied, among it the
// credentials, the shell files and the history of the user (the groups that nono always applies).
type policy struct {
	// Write are directories with read and write access.
	Write []string
	// Read are directories with read access.
	Read []string
	// ReadFiles are single files with read access.
	ReadFiles []string
}

// harnessState returns the directories that a known harness needs for its own state: its login,
// its settings, its logs. The runner creates them, since a harness that finds one missing makes it
// and the sandbox would deny that. Keyed by the name of the harness program. A harness that is not
// in the table gets the working directory and what the user adds (agent.sandbox-allow). The paths
// of opencode and of kiro-cli on macOS were tested with nono 0.71.0 and 0.82.0; OPEN: the paths of
// kiro-cli on Linux are not tested, and no ACP adapter of Claude Code is known yet.
func harnessState(name, home string) []string {
	switch name {
	case "opencode":
		return []string{filepath.Join(home, ".local", "share", "opencode"), filepath.Join(home, ".config", "opencode"),
			filepath.Join(home, ".local", "state", "opencode"), filepath.Join(home, ".cache", "opencode")}
	case "kiro-cli":
		data := filepath.Join(home, ".local", "share", "kiro-cli")
		if runtime.GOOS == "darwin" {
			data = filepath.Join(home, "Library", "Application Support", "kiro-cli")
		}
		return []string{data, filepath.Join(home, ".kiro")}
	}
	return nil
}

// sandboxInput is what the policy of one run is made of.
type sandboxInput struct {
	// Cwd is the working directory of the harness.
	Cwd string
	// RuntimeDir is the private directory of the runner and of the MCP server of the office.
	RuntimeDir string
	// Files are the files that the harness reads: the key or the token file of the agent, the
	// certificate of the hub, the program of the office that the harness starts as MCP server.
	Files []string
	// Harness is the command of the harness; its first word names the program.
	Harness []string
	// Allow and Read are the paths that the user adds in the settings of the agent launcher
	// (agent.sandbox-allow with write access, agent.sandbox-read without).
	Allow, Read []string
	Home        string
	Logf        func(string, ...any)
}

// buildPolicy makes the policy of a run. A path of the user that does not exist is left out with a
// warning: the sandbox would accept it without a word, and a typo would go unseen.
func buildPolicy(in sandboxInput) policy {
	var p policy
	p.Write = append(p.Write, in.Cwd, in.RuntimeDir)
	if len(in.Harness) > 0 {
		for _, d := range harnessState(filepath.Base(in.Harness[0]), in.Home) {
			if err := os.MkdirAll(d, 0o700); err != nil {
				in.Logf("warning: cannot make %s, the state directory of the harness: %v", d, err)
				continue
			}
			p.Write = append(p.Write, d)
		}
	}
	existing := func(list []string, what string) []string {
		var out []string
		for _, d := range list {
			if _, err := os.Stat(d); err != nil {
				in.Logf("warning: %s names %s, which does not exist; the sandbox leaves it out", what, d)
				continue
			}
			out = append(out, d)
		}
		return out
	}
	p.Write = append(p.Write, existing(in.Allow, "agent.sandbox-allow")...)
	p.Read = append(p.Read, existing(in.Read, "agent.sandbox-read")...)
	for _, f := range in.Files {
		if f != "" {
			p.ReadFiles = append(p.ReadFiles, f)
		}
	}
	p.Write, p.Read, p.ReadFiles = unique(p.Write), unique(p.Read), unique(p.ReadFiles)
	return p
}

// unique returns the sorted list without doubles and empty entries.
func unique(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// sandboxCommand returns the command that starts the harness inside the sandbox: nono with the
// policy as options, then the harness. nono needs the program of the harness by its full path.
// nono keeps the harness in its own process group, so the signals of Stop reach both.
func sandboxCommand(nono string, p policy, harness []string) ([]string, error) {
	prog, err := exec.LookPath(harness[0])
	if err != nil {
		return nil, fmt.Errorf("start the harness %q: %w", harness[0], err)
	}
	if prog, err = filepath.Abs(prog); err != nil {
		return nil, err
	}
	cmd := []string{nono, "run", "--silent"}
	for _, d := range p.Write {
		cmd = append(cmd, "--allow", d)
	}
	for _, d := range p.Read {
		cmd = append(cmd, "--read", d)
	}
	for _, f := range p.ReadFiles {
		cmd = append(cmd, "--read-file", f)
	}
	cmd = append(cmd, "--", prog)
	return append(cmd, harness[1:]...), nil
}

// harnessCommand returns the command that starts the harness: the harness itself with the sandbox
// off, else nono around it with the policy of this run. The harness reads the key or the token of
// the agent, the certificate of the hub and the office program that it starts as MCP server, and
// writes the working directory and the runtime directory of the office.
func (o Options) harnessCommand(logf func(string, ...any)) ([]string, error) {
	if o.nono == "" {
		return o.Harness, nil
	}
	home, _ := os.UserHomeDir()
	p := buildPolicy(sandboxInput{Cwd: o.Cwd, RuntimeDir: o.Config.RuntimeDir,
		Files:   []string{o.Config.KeyFile, o.Config.TokenFile, o.Config.CACert, o.Office},
		Harness: o.Harness, Allow: o.SandboxAllow, Read: o.SandboxRead, Home: home, Logf: logf})
	cmd, err := sandboxCommand(o.nono, p, o.Harness)
	if err != nil {
		return nil, err
	}
	logf("the harness runs in a sandbox (nono %s): write %s; read %s; files %s", NonoVersion,
		strings.Join(p.Write, ", "), strings.Join(p.Read, ", "), strings.Join(p.ReadFiles, ", "))
	return cmd, nil
}

// withSandboxHint adds the hint about a denied path to the error of a harness that stopped while
// the sandbox was on. nono does not always print which path it denied.
func (o Options) withSandboxHint(h interface{ Done() <-chan struct{} }, err error) error {
	if o.nono == "" {
		return err
	}
	select {
	case <-h.Done():
		return fmt.Errorf("%w\n%s", err, sandboxHint())
	default:
		return err
	}
}

// sandboxHint is added to the error of a harness that stopped right after its start in a sandbox:
// nono does not always say that it denied a path.
func sandboxHint() string {
	return "the harness runs in a sandbox, and a path that it needs may be denied. " +
		"Ask nono: nono why --path <path> --op read. Give the harness the path in agent.sandbox-allow " +
		"(read and write) or agent.sandbox-read (read only) in your configuration file"
}
