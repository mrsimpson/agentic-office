package contract

// Contract tests of the policy that the agent runner builds for the sandbox of the harness
// (bb-agent-runner, dec-agent-sandbox), through "office agent run" (if-cli) and the ACP test double
// as the harness. The first tests use the fake nono of tests/contracttest, which records its
// arguments and starts the harness without a sandbox, so they run everywhere. TestSandboxConfines
// uses the real nono in the version that the office names and skips where that is not installed.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// nonoCalls returns the lines that the fake nono recorded, one per start of a harness.
func nonoCalls(t *testing.T, file string) []string {
	t.Helper()
	b, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// waitInitialized waits until the harness of the run has been started and has answered.
func waitInitialized(t *testing.T, rec string) {
	t.Helper()
	contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool { return r.Kind() == "session/new" })
}

// TestSandboxPolicy: the runner starts the harness through nono, with the policy that it builds:
// write access to the working directory and the runtime directory, read access to the key, the
// certificate of the hub and the office program, and the harness by its full path. The paths that
// the user adds come in; one that does not exist is left out with a warning in the log.
func TestSandboxPolicy(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)

	work, extra, readOnly := t.TempDir(), t.TempDir(), t.TempDir()
	missing := filepath.Join(t.TempDir(), "typo")
	calls := filepath.Join(t.TempDir(), "nono-calls")
	bot.env = append(bot.env, "NONO_DOUBLE_RECORD="+calls)
	file := "agent:\n  sandbox-allow: [" + extra + ", " + missing + "]\n  sandbox-read: [" + readOnly + "]\n"
	p, rec := bot.agentRunIn(t, startDir(t, file, nil), nil, "--session", sid, "--cwd", work, "--role", "r", "--", contracttest.ACPDouble(t))
	waitInitialized(t, rec)

	lines := nonoCalls(t, calls)
	if len(lines) != 1 {
		t.Fatalf("want one start through nono, got %q", lines)
	}
	line := lines[0]
	for _, want := range []string{"run --silent", "--allow " + work, "--allow " + m.runtime, "--allow " + extra,
		"--read " + readOnly, "--read-file " + bot.key, "--read-file " + m.srv.CertFile, "-- " + contracttest.ACPDouble(t)} {
		if !strings.Contains(line, want) {
			t.Errorf("the nono call lacks %q:\n%s", want, line)
		}
	}
	if strings.Contains(line, missing) {
		t.Errorf("a path that does not exist must stay out of the policy:\n%s", line)
	}
	if !regexp.MustCompile(`--read-file \S+/office\b`).MatchString(line) {
		t.Errorf("the harness must read the office program that it starts as MCP server:\n%s", line)
	}
	if !strings.Contains(p.Stderr(), "warning: agent.sandbox-allow names "+missing) {
		t.Errorf("the runner must warn about the path that does not exist:\n%s", p.Stderr())
	}
	if !strings.Contains(p.Stderr(), "the harness runs in a sandbox (nono "+wantedNono+")") {
		t.Errorf("the runner must log the sandbox:\n%s", p.Stderr())
	}
}

// TestSandboxOffStartsHarnessDirectly: with the sandbox off, nono is not used at all.
func TestSandboxOffStartsHarnessDirectly(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)
	calls := filepath.Join(t.TempDir(), "nono-calls")
	bot.env = append(bot.env, "NONO_DOUBLE_RECORD="+calls)
	_, rec := bot.agentRunIn(t, startDir(t, "", nil), nil, "--session", sid, "--sandbox", "off", "--role", "r", "--", contracttest.ACPDouble(t))
	waitInitialized(t, rec)
	if lines := nonoCalls(t, calls); len(lines) != 0 {
		t.Errorf("with the sandbox off, nono must not start the harness: %q", lines)
	}
}

// TestSandboxPolicyOfTask: a run of one task builds the same policy.
func TestSandboxPolicyOfTask(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	work := t.TempDir()
	calls := filepath.Join(t.TempDir(), "nono-calls")
	bot.env = append(bot.env, "NONO_DOUBLE_RECORD="+calls)
	errOut, _, _ := bot.agentTask(t, "--task", "say nothing", "--cwd", work)
	lines := nonoCalls(t, calls)
	if len(lines) != 1 || !strings.Contains(lines[0], "--allow "+work) || !strings.Contains(lines[0], "--read-file "+bot.key) {
		t.Errorf("the task run must start the harness through nono with the policy: %q\n%s", lines, errOut)
	}
}

// TestSandboxConfines runs the harness in the real nono, in the version that the office names. A
// file outside the policy cannot be read or written by the harness; the working directory can. It
// skips on a host without that version of nono.
func TestSandboxConfines(t *testing.T) {
	t.Parallel()
	nono, err := exec.LookPath("nono")
	if err != nil {
		t.Skip("nono is not installed on this host")
	}
	if out, err := exec.Command(nono, "--version").Output(); err != nil || !strings.Contains(string(out), wantedNono) {
		t.Skipf("nono %s is not installed (found %q)", wantedNono, strings.TrimSpace(string(out)))
	}
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)

	// A secret in the home of the user, outside every path of the policy.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	secretDir, err := os.MkdirTemp(home, ".office-sandbox-test-")
	if err != nil {
		t.Skipf("cannot make a directory in the home directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(secretDir) })
	// The test gives the run a home directory below the real home. The default of the contract tests
	// lies in the temporary area, which the group system_read_macos of nono grants (it grants
	// /private/var); nono then refuses to start, since its own state directory lies in that grant.
	runHome, err := os.MkdirTemp(home, ".office-sandbox-home-")
	if err != nil {
		t.Skipf("cannot make a directory in the home directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runHome) })
	secret := filepath.Join(secretDir, "secret.txt")
	if err := os.WriteFile(secret, []byte("the key of the user\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	inside := filepath.Join(work, "inside.txt")
	if err := os.WriteFile(inside, []byte("project file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outsideWrite := filepath.Join(secretDir, "written.txt")
	insideWrite := filepath.Join(work, "written.txt")

	role := `please read "` + secret + `" and please write "` + outsideWrite + `" and please read "` + inside + `" and please write "` + insideWrite + `"`
	_, rec := bot.agentRunIn(t, startDir(t, "", nil), []string{"HOME=" + runHome, "PATH=" + filepath.Dir(nono) + string(os.PathListSeparator) + os.Getenv("PATH")},
		"--session", sid, "--cwd", work, "--role", role, "--", contracttest.ACPDouble(t))
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool { return r.Kind() == "write" && r["path"] == insideWrite })

	results := map[string]bool{}
	for _, r := range recs {
		if k := r.Kind(); k == "read" || k == "write" {
			results[k+" "+r["path"].(string)], _ = r["ok"].(bool)
		}
	}
	for key, want := range map[string]bool{
		"read " + secret:        false, // outside the policy
		"write " + outsideWrite: false, // outside the policy
		"read " + inside:        true,  // the working directory
		"write " + insideWrite:  true,
	} {
		got, seen := results[key]
		if !seen || got != want {
			t.Errorf("%s: could do it %t (seen %t), want %t", key, got, seen, want)
		}
	}
	if _, err := os.Stat(outsideWrite); err == nil {
		t.Error("the harness wrote a file outside the policy")
	}
}
