package contract

// Contract tests of the sandbox check of the agent runner (bb-agent-runner, dec-agent-sandbox)
// through "office agent run" (if-cli): the command needs the one version of nono that the office
// names, and it says what to install when that is not there. The checks use a fake nono that only
// answers --version (tests/contracttest), so they run everywhere. One test uses the real nono of
// the host when there is one.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// wantedNono is the version of nono that the office names (dec-agent-sandbox).
const wantedNono = contracttest.FakeNonoVersion

// sandboxRun runs "office agent run" in a start directory with the given project file and extra
// environment, and returns the exit code and stderr. The run needs no hub: the check comes first.
func sandboxRun(t *testing.T, file string, env []string, args ...string) (int, string) {
	t.Helper()
	start := startDir(t, file, nil)
	env = append([]string{"XDG_CONFIG_HOME=" + t.TempDir(), "OFFICE_SESSION=", "OFFICE_JSON=", "OFFICE_HUB=https://127.0.0.1:1"}, env...)
	_, errOut, code := contracttest.RunIn(t, start, "office", env, nil, append([]string{"agent", "run", "--session", "s1"}, args...)...)
	return code, errOut
}

// emptyPath is a PATH without nono. It holds the shell tools that a harness command may need.
func emptyPath(t *testing.T) string { return "PATH=" + t.TempDir() }

// TestSandboxNeedsNono: with the sandbox on (the default), a missing nono, another version and a
// program that gives no version end the command with exit 1. The error names the wanted version,
// says what is wrong, and gives the download link, so that an agent knows what to do. The command
// does nothing else first: the hub is not even reachable here.
func TestSandboxNeedsNono(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		env  func(t *testing.T) []string
		want string // what the error says is wrong
	}{
		{"missing", func(t *testing.T) []string { return []string{emptyPath(t)} }, "nono is not installed"},
		{"older", func(*testing.T) []string { return []string{"NONO_DOUBLE_VERSION=0.71.0"} }, "nono 0.71.0 is installed"},
		{"newer", func(*testing.T) []string { return []string{"NONO_DOUBLE_VERSION=1.0.0"} }, "nono 1.0.0 is installed"},
		{"no number", func(*testing.T) []string { return []string{"NONO_DOUBLE_VERSION=unknown"} }, "gave no version number"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			code, errOut := sandboxRun(t, "", c.env(t), "--harness", "kiro")
			if code != 1 {
				t.Errorf("exit %d, want 1:\n%s", code, errOut)
			}
			for _, s := range []string{"the sandbox needs nono " + wantedNono, c.want,
				"https://github.com/nolabs-ai/nono/releases/tag/v" + wantedNono, "run this command again", "--sandbox off"} {
				if !strings.Contains(errOut, s) {
					t.Errorf("the error lacks %q:\n%s", s, errOut)
				}
			}
		})
	}
}

// TestSandboxCheckComesFirst: the check is the first thing a run does, also for a task and for a
// team agent. It refuses before the command asks for a confirmation or touches the hub.
func TestSandboxCheckComesFirst(t *testing.T) {
	t.Parallel()
	old := []string{"NONO_DOUBLE_VERSION=0.71.0"}
	for name, args := range map[string][]string{
		"task":       {"--task", "x", "--harness", "kiro"},
		"team agent": {"--team-agent", "minutes", "--harness", "kiro"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			start := startDir(t, "", nil)
			env := append([]string{"XDG_CONFIG_HOME=" + t.TempDir(), "OFFICE_SESSION=", "OFFICE_JSON=", "OFFICE_TENANT=acme", "OFFICE_HUB=https://127.0.0.1:1"}, old...)
			_, errOut, code := contracttest.RunIn(t, start, "office", env, nil, append([]string{"agent", "run"}, args...)...)
			if code != 1 || !strings.Contains(errOut, "nono 0.71.0 is installed") {
				t.Errorf("exit %d, want 1 and the version error:\n%s", code, errOut)
			}
		})
	}
}

// TestSandboxOff: with the sandbox off, by the flag or by the configuration, the command does not
// look for nono. The run then goes on and fails later, at the hub that is not there: the error
// does not mention nono.
func TestSandboxOff(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		file string
		args []string
	}{
		"flag":           {"", []string{"--sandbox", "off"}},
		"project file":   {"agent:\n  sandbox: off\n", nil},
		"flag over file": {"agent:\n  sandbox: nono\n", []string{"--sandbox", "off"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, errOut := sandboxRun(t, c.file, []string{emptyPath(t)}, append(c.args, "--harness", "kiro")...)
			if code == 0 || strings.Contains(errOut, "nono") {
				t.Errorf("exit %d, want a failure that does not name nono:\n%s", code, errOut)
			}
		})
	}
}

// TestSandboxFlagOverFile: the flag beats the file, so --sandbox nono turns a sandbox that the
// file switched off back on.
func TestSandboxFlagOverFile(t *testing.T) {
	t.Parallel()
	code, errOut := sandboxRun(t, "agent:\n  sandbox: off\n", []string{emptyPath(t)}, "--sandbox", "nono", "--harness", "kiro")
	if code != 1 || !strings.Contains(errOut, "nono is not installed") {
		t.Errorf("exit %d, want 1 and nono is not installed:\n%s", code, errOut)
	}
}

// TestSandboxValues: a value other than nono and off is a usage error, in the flag and in a file.
func TestSandboxValues(t *testing.T) {
	t.Parallel()
	code, errOut := sandboxRun(t, "", nil, "--sandbox", "docker", "--harness", "kiro")
	if code != 2 || !strings.Contains(errOut, "--sandbox must be nono or off") {
		t.Errorf("flag: exit %d:\n%s", code, errOut)
	}
	code, errOut = sandboxRun(t, "agent:\n  sandbox: docker\n", nil, "--harness", "kiro")
	if code != 2 || !strings.Contains(errOut, "key agent.sandbox: must be nono or off") {
		t.Errorf("file: exit %d:\n%s", code, errOut)
	}
}

// TestSandboxConfigShow: "office config show" lists agent.sandbox with its default, nono. A team
// agent definition has no key for the sandbox (the schema office.agent.v1 does not know one), so
// it cannot switch the sandbox off (dec-team-agents).
func TestSandboxConfigShow(t *testing.T) {
	t.Parallel()
	start := startDir(t, "", nil)
	out, _, code := contracttest.RunIn(t, start, "office", []string{"XDG_CONFIG_HOME=" + t.TempDir(), "OFFICE_SESSION="}, nil, "config", "show")
	if code != 0 || !regexp.MustCompile(`agent\.sandbox +"nono" +default\n`).MatchString(out) {
		t.Errorf("config show: exit %d:\n%s", code, out)
	}
}

// TestSandboxRealNono: with the real nono of the host, the check passes only for the version that
// the office names. A host with another version gets the error with that version; a host with the
// right version gets no sandbox error. It skips on a host without nono.
func TestSandboxRealNono(t *testing.T) {
	t.Parallel()
	real, err := exec.LookPath("nono")
	if err != nil {
		t.Skip("nono is not installed on this host")
	}
	// A directory that holds only a link to the real nono, so that the fake does not come first.
	dir := t.TempDir()
	if err := os.Symlink(real, filepath.Join(dir, "nono")); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(real, "--version").Output()
	if err != nil {
		t.Skipf("nono --version: %v", err)
	}
	have := regexp.MustCompile(`\d+\.\d+\.\d+`).FindString(string(out))
	code, errOut := sandboxRun(t, "", []string{"PATH=" + dir}, "--harness", "kiro")
	if have == wantedNono {
		if strings.Contains(errOut, "the sandbox needs nono") {
			t.Errorf("nono %s is the wanted version, but the check failed:\n%s", have, errOut)
		}
		return
	}
	if code != 1 || !strings.Contains(errOut, "nono "+have+" is installed") || !strings.Contains(errOut, "the sandbox needs nono "+wantedNono) {
		t.Errorf("real nono %s: exit %d:\n%s", have, code, errOut)
	}
}
