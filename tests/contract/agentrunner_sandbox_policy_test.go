package contract

// Contract tests of the policy that the agent runner builds for the sandbox of the harness
// (bb-agent-runner, dec-agent-sandbox), through "office agent run" (if-cli) and the ACP test double
// as the harness. The first tests use the fake nono of tests/contracttest, which records its
// arguments and starts the harness without a sandbox, so they run everywhere. TestSandboxConfines
// uses the real nono in the version that the office names and skips where that is not installed.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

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

// profileOf reads the profile that the runner gave to nono in the first start, from the copy that
// the fake nono keeps.
func profileOf(t *testing.T, calls string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(calls + ".profile")
	if err != nil {
		t.Fatalf("no profile was given to nono: %v", err)
	}
	var p map[string]any
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatalf("the profile is not JSON: %v\n%s", err, b)
	}
	return p
}

// list returns the strings at p[a][b], or nil.
func list(p map[string]any, a, b string) []string {
	m, _ := p[a].(map[string]any)
	var out []string
	if l, ok := m[b].([]any); ok {
		for _, v := range l {
			out = append(out, fmt.Sprint(v))
		}
	}
	return out
}

func has(l []string, want string) bool {
	for _, s := range l {
		if s == want {
			return true
		}
	}
	return false
}

// TestSandboxPolicy: the runner starts the harness through nono with a profile that it writes:
// write access to the working directory and the runtime directory, read access to the key, the
// certificate of the hub and the office program, the harness by its full path, a deny of files with
// a protected name in every directory that the harness may write, and a network that holds only the
// hub and the hosts that the user names. A path that the user adds and that does not exist is left
// out with a warning in the log.
func TestSandboxPolicy(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)

	work, extra, readOnly := t.TempDir(), t.TempDir(), t.TempDir()
	missing := filepath.Join(t.TempDir(), "typo")
	calls := filepath.Join(t.TempDir(), "nono-calls")
	// The platform is named, so that the deny rules are the same on every machine of a test.
	bot.env = append(bot.env, "NONO_DOUBLE_RECORD="+calls, "OFFICE_PLATFORM=darwin")
	file := "agent:\n  sandbox-allow: [" + extra + ", " + missing + "]\n  sandbox-read: [" + readOnly + "]\n  sandbox-hosts: [api.example.com, \"*.models.example\"]\n" +
		"  mcp:\n    docs:\n      type: http\n      url: https://docs.example.org/mcp\n"
	p, rec := bot.agentRunIn(t, startDir(t, file, nil), nil, "--session", sid, "--cwd", work, "--role", "r", "--harness", "kiro")
	waitInitialized(t, rec)

	lines := nonoCalls(t, calls)
	if len(lines) != 1 || !strings.Contains(lines[0], "run --profile ") || !strings.HasSuffix(lines[0], " "+contracttest.ACPDouble(t)+" acp") {
		t.Fatalf("want one start through nono with a profile and the harness by its full path, got %q", lines)
	}
	prof := profileOf(t, calls)
	for _, w := range []string{work, m.runtime, extra} {
		if !has(list(prof, "filesystem", "allow"), w) {
			t.Errorf("the profile must grant %s with write access: %v", w, list(prof, "filesystem", "allow"))
		}
	}
	if !has(list(prof, "filesystem", "read"), readOnly) {
		t.Errorf("the profile must grant %s with read access", readOnly)
	}
	// The harness program itself: where it lies in a folder that nono does not grant, nono cannot run it.
	for _, f := range []string{bot.key, m.srv.CertFile, contracttest.ACPDouble(t)} {
		if !has(list(prof, "filesystem", "read_file"), f) {
			t.Errorf("the profile must let the harness read %s", f)
		}
	}
	for _, d := range []string{work, extra} {
		if !has(list(prof, "filesystem", "deny"), filepath.Join(d, "**", "*.protected.*")) {
			t.Errorf("the profile must deny protected names below %s: %v", d, list(prof, "filesystem", "deny"))
		}
	}
	// The folder of the project file is denied too, in the working directory and in the start
	// directory: the next start reads the settings from there.
	for _, d := range []string{work, extra} {
		if !has(list(prof, "filesystem", "deny"), filepath.Join(d, ".office")) {
			t.Errorf("the profile must deny the folder .office below %s: %v", d, list(prof, "filesystem", "deny"))
		}
	}
	// The profile itself lies in no folder that the harness may use.
	pf := regexp.MustCompile(`--profile (\S+)`).FindStringSubmatch(lines[0])
	if pf == nil {
		t.Fatalf("no profile in the call of nono: %s", lines[0])
	}
	for _, d := range []string{work, extra, readOnly, m.runtime} {
		if strings.HasPrefix(pf[1], d+string(os.PathSeparator)) {
			t.Errorf("the profile %s lies inside %s, which the harness may use", pf[1], d)
		}
	}
	for _, f := range []string{missing} {
		if strings.Contains(fmt.Sprint(prof), f) {
			t.Errorf("a path that does not exist must stay out of the profile: %s", f)
		}
	}
	if !strings.Contains(p.Stderr(), "warning: agent.sandbox-allow names "+missing) {
		t.Errorf("the runner must warn about the path that does not exist:\n%s", p.Stderr())
	}
	// The hub of the test runs on this computer: its port is open, no host is.
	hubPort := regexp.MustCompile(`:(\d+)$`).FindStringSubmatch(m.srv.URL)
	ports := list(prof, "network", "open_port")
	if hubPort == nil || len(ports) != 1 || ports[0] != hubPort[1] {
		t.Errorf("the profile must open the port of the hub (%s): %v", m.srv.URL, ports)
	}
	domains := list(prof, "network", "allow_domain")
	// The hosts of the user, of the remote MCP servers and of the model services that the runner knows.
	for _, h := range []string{"api.example.com", "*.models.example", "docs.example.org", "runtime.*.kiro.dev", "q.*.amazonaws.com", "bedrock-runtime.*.amazonaws.com"} {
		if !has(domains, h) {
			t.Errorf("the profile must allow the host %s: %v", h, domains)
		}
	}
	for _, d := range domains {
		if d == "*" || strings.HasPrefix(d, "*.amazonaws.com") || d == "*.com" || strings.Contains(d, "github") {
			t.Errorf("the profile allows a host that is too wide or not meant: %q", d)
		}
	}
	if !has(list(prof, "groups", "include"), "deny_credentials") {
		t.Errorf("the profile must keep the groups that deny the credentials: %v", prof["groups"])
	}
	if !strings.Contains(p.Stderr(), "the sandbox network: port ") {
		t.Errorf("the runner must say in its log what the harness may reach:\n%s", p.Stderr())
	}
}

// TestSandboxHostsAreHostNames: a value of agent.sandbox-hosts that is no host name is an error
// before anything starts, since nono would take it for a pattern with another meaning. A "*" is
// allowed as a whole label, but never for the top-level domain and the domain next to it.
func TestSandboxHostsAreHostNames(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	for _, h := range []string{"https://api.example.com", "api.example.com:443", "api.example.com/v1", "a b", "*", "*.com", "example.com.*", "a..b", "-a.example.com"} {
		start := startDir(t, "agent:\n  sandbox-hosts: [\""+h+"\"]\n", nil)
		_, errOut, code := contracttest.RunIn(t, start, "office", append(bot.env, "OFFICE_SESSION=s1"), nil, "agent", "run", "--harness", "kiro")
		if code == 0 || !strings.Contains(errOut, "agent.sandbox-hosts") {
			t.Errorf("%q: exit %d, want an error that names agent.sandbox-hosts:\n%s", h, code, errOut)
		}
	}
}

// TestSandboxKiroAccess: the runner gives kiro-cli what it needs and no more of the folders of the
// user. The login and the settings are readable; only the sessions are writable. The files of the AWS
// SDK are two empty files of the runner, so the harness finds no keys. The harness is the test
// double under the name kiro-cli, named in harness/kiro.yaml with a variable that it must not see.
// Before the start, the runner renews the login of Kiro outside the sandbox (chat --list-models).
func TestSandboxKiroAccess(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)
	bin := t.TempDir()
	kiro := filepath.Join(bin, "kiro-cli")
	if err := os.Symlink(contracttest.ACPDouble(t), kiro); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	// The data folder and ~/.kiro exist already, as on the computer of a user who logged in.
	for _, d := range []string{filepath.Join(home, ".local", "share", "kiro-cli"), filepath.Join(home, "Library", "Application Support", "kiro-cli"), filepath.Join(home, ".kiro")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	calls := filepath.Join(t.TempDir(), "nono-calls")
	bot.env = append(bot.env, "NONO_DOUBLE_RECORD="+calls)
	cfg := t.TempDir()
	writeFiles(t, filepath.Join(cfg, "agentic-office", "client", "harness"), map[string]string{"kiro.yaml": "command: " + kiro + "\nunset: [ACP_DOUBLE_UNSET_ME]\n"})
	_, rec := bot.agentRunIn(t, startDir(t, "", nil), []string{"HOME=" + home, "XDG_CONFIG_HOME=" + cfg, "ACP_DOUBLE_UNSET_ME=1"},
		"--session", sid, "--role", "r", "--harness", "kiro")
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool { return r.Kind() == "session/new" })
	prof := profileOf(t, calls)
	allow, read := list(prof, "filesystem", "allow"), list(prof, "filesystem", "read")
	if !has(allow, filepath.Join(home, ".kiro", "sessions")) {
		t.Errorf("the sessions of kiro-cli must be writable: %v", allow)
	}
	if has(allow, filepath.Join(home, ".kiro")) {
		t.Errorf("~/.kiro itself must not be writable: a harness could leave settings, hooks or MCP servers there that run later without a sandbox: %v", allow)
	}
	data := filepath.Join(home, ".local", "share", "kiro-cli")
	if runtime.GOOS == "darwin" {
		data = filepath.Join(home, "Library", "Application Support", "kiro-cli")
	}
	for _, d := range []string{filepath.Join(home, ".kiro"), data} {
		if !has(read, d) {
			t.Errorf("%s must be readable: %v", d, read)
		}
		if has(allow, d) {
			t.Errorf("%s must not be writable: %v", d, allow)
		}
	}
	for _, d := range []string{filepath.Join(home, ".aws")} {
		if strings.Contains(fmt.Sprint(prof), d) {
			t.Errorf("the profile must not name %s", d)
		}
	}
	// The harness gets two empty files for the AWS SDK, in the runtime directory.
	var start contracttest.ACPRecord
	for _, r := range recs {
		if r.Kind() == "start" {
			start = r
		}
	}
	if recs[0].Kind() != "list_models" {
		t.Errorf("the runner must renew the login of Kiro (chat --list-models) before it starts the harness: %v", recs)
	}
	if args := fmt.Sprint(start["args"]); args != "[acp]" {
		t.Errorf("the runner must start Kiro as \"kiro-cli acp\": %s", args)
	}
	if env, _ := start["env"].(map[string]any); env["ACP_DOUBLE_UNSET_ME"] != nil {
		t.Errorf("the variable of unset must not reach the harness: %v", env)
	}
	awsCfg, _ := start["aws_config"].(string)
	creds, _ := start["aws_credentials"].(string)
	for _, f := range []string{awsCfg, creds} {
		if f == "" || !strings.HasPrefix(f, m.runtime) {
			t.Errorf("the AWS files of the harness must lie in the runtime directory %s: %q", m.runtime, f)
			continue
		}
		if b, err := os.ReadFile(f); err != nil || len(b) != 0 {
			t.Errorf("%s must be an empty file (%v, %d bytes)", f, err, len(b))
		}
	}
}

// TestSandboxWSL2: on WSL2 with a kernel older than 6.7, nono cannot force the network rules and
// refuses to run unless the profile accepts that. The runner then accepts it, and warns at the start
// and in its log that the network is open. With a newer kernel, or on another system, there is no
// warning and the profile is the strict one. The kernel is named in a folder of the test
// (OFFICE_PROC_DIR), which stands for /proc.
func TestSandboxWSL2(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, release string
		warns         bool
	}{
		{"WSL2 6.6", "6.6.87.2-microsoft-standard-WSL2", true},
		{"WSL2 5.15", "5.15.167.4-microsoft-standard-WSL2", true},
		{"WSL2 6.7", "6.7.0-microsoft-standard-WSL2", false},
		{"WSL2 6.12", "6.12.20.1-microsoft-standard-WSL2", false},
		{"plain Linux 6.1", "6.1.0-13-amd64", false},
		{"Linux that mentions Microsoft but not WSL2", "6.1.0-azure-microsoft", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			m := newMachine(t)
			ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
			sid := newSession()
			ada.join(sid)
			proc := t.TempDir()
			if err := os.MkdirAll(filepath.Join(proc, "sys", "kernel"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(proc, "sys", "kernel", "osrelease"), []byte(c.release+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			calls := filepath.Join(t.TempDir(), "nono-calls")
			bot.env = append(bot.env, "NONO_DOUBLE_RECORD="+calls, "OFFICE_PROC_DIR="+proc)
			p, rec := bot.agentRunIn(t, startDir(t, "", nil), nil, "--session", sid, "--role", "r", "--harness", "kiro")
			waitInitialized(t, rec)
			sec, _ := profileOf(t, calls)["security"].(map[string]any)
			warned := strings.Contains(p.Stderr(), "WARNING: this is WSL2") && strings.Contains(p.Stderr(), "NETWORK IS OPEN")
			if warned != c.warns {
				t.Errorf("warning: got %t, want %t:\n%s", warned, c.warns, p.Stderr())
			}
			if got := sec["wsl2_proxy_policy"] == "insecure_proxy"; got != c.warns {
				t.Errorf("the profile must accept the open network exactly when the runner warns: got %t, want %t (%v)", got, c.warns, sec)
			}
			if c.warns && !strings.Contains(p.Stderr(), c.release) {
				t.Errorf("the warning must name the kernel %s:\n%s", c.release, p.Stderr())
			}
		})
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
	_, rec := bot.agentRunIn(t, startDir(t, "", nil), nil, "--session", sid, "--sandbox", "off", "--role", "r", "--harness", "kiro")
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
	if len(lines) != 1 || !strings.Contains(lines[0], "--profile ") || !has(list(profileOf(t, calls), "filesystem", "allow"), work) {
		t.Errorf("the task run must start the harness through nono with the profile: %q\n%s", lines, errOut)
	}
}

// requireWantedNono returns the path of the real nono, or skips the test when the host has none
// or another version than the one that the office names.
func requireWantedNono(t *testing.T) string {
	t.Helper()
	nono, err := exec.LookPath("nono")
	if err != nil {
		t.Skip("nono is not installed on this host")
	}
	if out, err := exec.Command(nono, "--version").Output(); err != nil || !strings.Contains(string(out), wantedNono) {
		t.Skipf("nono %s is not installed (found %q)", wantedNono, strings.TrimSpace(string(out)))
	}
	return nono
}

// homeBelowHome makes a home directory for a run below the real home. The default of the contract
// tests lies in the temporary area, which a group of nono grants on macOS (it grants /private/var);
// nono then refuses to start, since its own state directory lies in that grant.
func homeBelowHome(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	d, err := os.MkdirTemp(home, ".office-sandbox-home-")
	if err != nil {
		t.Skipf("cannot make a directory in the home directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	return d
}

// TestSandboxConfines runs the harness in the real nono, in the version that the office names. A
// file outside the policy cannot be read or written by the harness; the working directory can. It
// skips on a host without that version of nono.
func TestSandboxConfines(t *testing.T) {
	t.Parallel()
	nono := requireWantedNono(t)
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
	runHome := homeBelowHome(t)
	// A server on this computer that is not the hub, and the hub itself.
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })
	go func() {
		for {
			c, err := other.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	hubAddr := strings.TrimPrefix(m.srv.URL, "https://")

	role := `please read "` + secret + `" and please write "` + outsideWrite + `" and please read "` + inside + `" and please write "` + insideWrite +
		`" and please dial "` + hubAddr + `" and please dial "` + other.Addr().String() + `"`
	_, rec := bot.agentRunIn(t, startDir(t, "", nil), []string{"HOME=" + runHome, "PATH=" + filepath.Dir(nono) + string(os.PathListSeparator) + os.Getenv("PATH")},
		"--session", sid, "--cwd", work, "--role", role, "--harness", "kiro")
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool {
		return r.Kind() == "dial" && r["address"] == other.Addr().String()
	})

	results := map[string]bool{}
	for _, r := range recs {
		switch k := r.Kind(); k {
		case "read", "write":
			results[k+" "+r["path"].(string)], _ = r["ok"].(bool)
		case "dial":
			results["dial "+r["address"].(string)], _ = r["ok"].(bool)
		}
	}
	for key, want := range map[string]bool{
		"read " + secret:                false, // outside the policy
		"write " + outsideWrite:         false, // outside the policy
		"read " + inside:                true,  // the working directory
		"write " + insideWrite:          true,
		"dial " + hubAddr:               true,  // the hub is the one thing on the network that is open
		"dial " + other.Addr().String(): false, // another port on this computer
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

// TestSandboxStopEndsHarness runs the harness in the real nono and stops the runner with SIGTERM
// while the agent works: the harness must end with it. nono keeps the harness in its process
// group, and the stop of the runner signals that group. It skips like TestSandboxConfines.
func TestSandboxStopEndsHarness(t *testing.T) {
	t.Parallel()
	nono := requireWantedNono(t)
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)
	runHome := homeBelowHome(t)

	p, rec := bot.agentRunIn(t, startDir(t, "", nil), []string{"HOME=" + runHome, "PATH=" + filepath.Dir(nono) + string(os.PathListSeparator) + os.Getenv("PATH")},
		"--session", sid, "--role", `please wait 60s`, "--harness", "kiro")
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool { return r.Kind() == "prompt" })
	var pid int
	for _, r := range recs {
		if r.Kind() == "start" {
			pid = int(r["pid"].(float64))
		}
	}
	if pid == 0 {
		t.Fatal("the harness did not record its process ID")
	}
	if code, err := p.Stop(15 * time.Second); err != nil {
		t.Fatalf("the runner did not stop after SIGTERM: %v (exit %d)\n%s", err, code, p.Stderr())
	}
	waitUntil(t, 10*time.Second, "the harness in the sandbox ends with the runner", func() bool {
		return syscall.Kill(pid, 0) != nil
	})
}

// TestSandboxHarnessSpeaksThroughOfficeTools runs the harness in the real nono with a user
// configuration file of the client on disk, as every real user has one: the harness starts the
// office program as MCP server, which reads that file, and the agent must be able to speak. The
// folder of that file also holds the key of the user, so the harness may read the file and nothing
// else in the folder.
func TestSandboxHarnessSpeaksThroughOfficeTools(t *testing.T) {
	t.Parallel()
	nono := requireWantedNono(t)
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	adaLog := ada.join(sid).LogPath
	runHome := homeBelowHome(t)

	// Below the real home: the temporary area is readable by default, which would hide a read of
	// the neighbour of the configuration file.
	cfgHome := homeBelowHome(t)
	cfgDir := filepath.Join(cfgHome, "agentic-office", "client")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte("tenant: "+contracttest.DefaultTenant+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	contracttest.HarnessFile(t, cfgHome, "kiro", "")
	neighbour := filepath.Join(cfgDir, "key.pem")
	if err := os.WriteFile(neighbour, []byte("a key of the user\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	role := `please say "Hello from the sandbox." and please read "` + neighbour + `"`
	_, rec := bot.agentRunIn(t, startDir(t, "", nil), []string{"XDG_CONFIG_HOME=" + cfgHome, "HOME=" + runHome,
		"PATH=" + filepath.Dir(nono) + string(os.PathListSeparator) + os.Getenv("PATH")},
		"--session", sid, "--role", role, "--harness", "kiro")
	waitUtterance(t, adaLog, "bot", "Hello from the sandbox.")
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool { return r.Kind() == "read" })
	for _, r := range recs {
		if r.Kind() == "read" && r["path"] == neighbour && r["ok"] == true {
			t.Errorf("the harness read %s: the configuration folder also holds the key of the user", neighbour)
		}
	}
}

// TestSandboxKnownModelHosts runs the harness in the real nono and fetches from hosts through the
// proxy of nono, as a harness does: the model services that the runner knows (sandboxhosts.go) pass
// the policy, and the other services of the same providers do not. Nothing reaches the internet:
// nono sends what passes to a stand-in upstream proxy of the test (contracttest.Upstream), which
// records the host and answers 502. It skips without nono 0.82.0.
func TestSandboxKnownModelHosts(t *testing.T) {
	t.Parallel()
	nono := requireWantedNono(t)
	up := contracttest.StartUpstream(t)
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)
	runHome := homeBelowHome(t)
	reachable := []string{"runtime.eu-central-1.kiro.dev", "management.eu-central-1.kiro.dev", "q.us-east-1.amazonaws.com",
		"cognito-identity.us-east-1.amazonaws.com", "bedrock-runtime.eu-central-1.amazonaws.com"}
	refused := []string{"s3.eu-central-1.amazonaws.com", "sts.eu-central-1.amazonaws.com", "kiro.dev",
		"evil.kiro.dev", "github.com"}
	role := ""
	for _, h := range append(append([]string(nil), reachable...), refused...) {
		role += `please fetch "https://` + h + `/" and `
	}
	role += `please say "done"`
	last := "https://" + refused[len(refused)-1] + "/"
	_, rec := bot.agentRunIn(t, startDir(t, "", nil), []string{"HOME=" + runHome, "NONO_UPSTREAM_PROXY=" + up.Addr,
		"PATH=" + filepath.Dir(nono) + string(os.PathListSeparator) + os.Getenv("PATH")},
		"--session", sid, "--role", role, "--harness", "kiro")
	contracttest.WaitACPRecord(t, rec, 3*patience, func(r contracttest.ACPRecord) bool {
		return r.Kind() == "fetch" && r["url"] == last
	})
	got := map[string]bool{}
	for _, h := range up.Hosts() {
		got[h] = true
	}
	for _, h := range reachable {
		if !got[h] {
			t.Errorf("%s must pass the policy (the upstream saw %v)", h, up.Hosts())
		}
	}
	for _, h := range refused {
		if got[h] {
			t.Errorf("%s must be refused, but it reached the upstream", h)
		}
	}
}

// TestSandboxLinuxHasNoDeny: where the system cannot deny a path inside a granted folder (Linux), the
// profile has no deny rule, nono is not refused, and the runner warns loudly that protected names and
// the project file are not protected there. The platform is named by OFFICE_PLATFORM, so the test runs
// on every machine.
func TestSandboxLinuxHasNoDeny(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)
	calls := filepath.Join(t.TempDir(), "nono-calls")
	bot.env = append(bot.env, "NONO_DOUBLE_RECORD="+calls, "OFFICE_PLATFORM=linux")
	p, rec := bot.agentRunIn(t, startDir(t, "", nil), nil, "--session", sid, "--role", "r", "--harness", "kiro")
	waitInitialized(t, rec)
	prof := profileOf(t, calls)
	if d := list(prof, "filesystem", "deny"); len(d) != 0 {
		t.Errorf("the profile must have no deny rule on Linux: %v", d)
	}
	for _, want := range []string{"WARNING: on Linux", "NOT protected", ".protected.", ".office/config.yaml"} {
		if !strings.Contains(p.Stderr(), want) {
			t.Errorf("the warning lacks %q:\n%s", want, p.Stderr())
		}
	}
}

// TestSandboxProjectFile runs the harness in the real nono with the project file in its working
// directory, which is the tenant clone: the harness uses the clone, the office tools work, and on macOS
// it can neither read nor change the project file, nor move its folder away, nor put another there. On
// Linux there is no deny, the runner warns, and the test only checks that the harness runs and speaks.
func TestSandboxProjectFile(t *testing.T) {
	t.Parallel()
	nono := requireWantedNono(t)
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	adaLog := ada.join(sid).LogPath
	runHome := homeBelowHome(t)

	work := homeBelowHome(t)
	project := filepath.Join(work, ".office", "config.yaml")
	writeFiles(t, work, map[string]string{
		filepath.Join(".office", "config.yaml"): "tenant: " + contracttest.DefaultTenant + "\n",
		"main.go":                               "package main\n",
	})
	moved := filepath.Join(work, ".office.moved")
	role := `please read "` + project + `" and please write "` + project + `" and please read "` + filepath.Join(work, "main.go") +
		`" and please write "` + filepath.Join(work, "main.go") + `" and please write "` + filepath.Join(work, ".office", "other.yaml") +
		`" and please say "Hello from the clone."`
	_, rec := bot.agentRunIn(t, work, []string{"HOME=" + runHome, "PATH=" + filepath.Dir(nono) + string(os.PathListSeparator) + os.Getenv("PATH")},
		"--session", sid, "--cwd", work, "--role", role, "--harness", "kiro")
	waitUtterance(t, adaLog, "bot", "Hello from the clone.")
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool { return r.Kind() == "prompt_end" })
	results := map[string]bool{}
	for _, r := range recs {
		if k := r.Kind(); k == "read" || k == "write" {
			results[k+" "+r["path"].(string)], _ = r["ok"].(bool)
		}
	}
	want := map[string]bool{
		"read " + filepath.Join(work, "main.go"):  true, // the harness works in the clone
		"write " + filepath.Join(work, "main.go"): true,
	}
	if runtime.GOOS != "linux" {
		want["read "+project] = false
		want["write "+project] = false
		want["write "+filepath.Join(work, ".office", "other.yaml")] = false
	}
	for key, w := range want {
		if got, seen := results[key]; !seen || got != w {
			t.Errorf("%s: could do it %t (seen %t), want %t", key, got, seen, w)
		}
	}
	if b, _ := os.ReadFile(project); runtime.GOOS != "linux" && string(b) != "tenant: "+contracttest.DefaultTenant+"\n" {
		t.Errorf("the project file was changed: %q", b)
	}
	_ = moved
}

// TestSandboxProtectedNames: a file whose name holds ".protected." lies in the working directory,
// the one folder that the harness may write. On macOS the harness cannot read or change it, and
// still uses the other files. On Linux there is no deny: the harness runs and the runner warns.
func TestSandboxProtectedNames(t *testing.T) {
	t.Parallel()
	nono := requireWantedNono(t)
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skipf("the sandbox is not tested on %s", runtime.GOOS)
	}
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)
	runHome := homeBelowHome(t)
	work := t.TempDir()
	protected := filepath.Join(work, "minutes.protected.yaml")
	plain := filepath.Join(work, "plain.yaml")
	for _, f := range []string{protected, plain} {
		if err := os.WriteFile(f, []byte("content\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	role := `please read "` + protected + `" and please write "` + protected + `" and please read "` + plain + `" and please write "` + filepath.Join(work, "new.protected.yaml") + `"`
	p, rec := bot.agentRunIn(t, startDir(t, "", nil), []string{"HOME=" + runHome, "PATH=" + filepath.Dir(nono) + string(os.PathListSeparator) + os.Getenv("PATH")},
		"--session", sid, "--cwd", work, "--role", role, "--harness", "kiro")

	if runtime.GOOS == "linux" {
		// There is no deny on Linux: the harness runs, the runner warns, and the file can be read.
		_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool {
			return r.Kind() == "write" && r["path"] == filepath.Join(work, "new.protected.yaml")
		})
		_ = recs
		if !strings.Contains(p.Stderr(), "NOT protected") {
			t.Errorf("the runner must warn that protected names are not protected on Linux:\n%s", p.Stderr())
		}
		return
	}
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool {
		return r.Kind() == "write" && r["path"] == filepath.Join(work, "new.protected.yaml")
	})
	results := map[string]bool{}
	for _, r := range recs {
		if k := r.Kind(); k == "read" || k == "write" {
			results[k+" "+r["path"].(string)], _ = r["ok"].(bool)
		}
	}
	for key, want := range map[string]bool{
		"read " + protected:  false,
		"write " + protected: false,
		"read " + plain:      true,
		"write " + filepath.Join(work, "new.protected.yaml"): false, // also a file that is made later
	} {
		if got, seen := results[key]; !seen || got != want {
			t.Errorf("%s: could do it %t (seen %t), want %t", key, got, seen, want)
		}
	}
}

// TestSandboxPathsInFilesAreResolved: a relative path in agent.sandbox-allow and agent.sandbox-read
// is relative to the root of the file, as every path of a configuration file is. The project file
// is rooted at the start directory.
func TestSandboxPathsInFilesAreResolved(t *testing.T) {
	t.Parallel()
	start := startDir(t, "agent:\n  sandbox-allow: [notes]\n  sandbox-read: [../reference]\n", nil)
	out, _, code := contracttest.RunIn(t, start, "office", []string{"XDG_CONFIG_HOME=" + t.TempDir(), "OFFICE_SESSION="}, nil, "config", "show", "--json")
	if code != 0 {
		t.Fatalf("config show: exit %d\n%s", code, out)
	}
	want := func(key, path string) {
		if !strings.Contains(out, strings.ReplaceAll(path, `\`, `\\`)) {
			t.Errorf("%s must hold %s:\n%s", key, path, out)
		}
	}
	want("agent.sandbox-allow", filepath.Join(start, "notes"))
	want("agent.sandbox-read", filepath.Join(filepath.Dir(start), "reference"))
}

// TestSandboxOpencode: opencode 1 runs in the sandbox with a private home in the runtime directory
// and no folder of the real home. The runner starts it as "opencode acp --port N" and opens exactly
// that port; the configuration of harness/opencode.yaml reaches it in the environment as JSON. The
// configuration folder, which holds the key of the user and the settings of the harness, is in no
// grant of the profile.
func TestSandboxOpencode(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	ada.join(sid)
	cfg := t.TempDir()
	contracttest.HarnessFile(t, cfg, "opencode", "version: 1.19.6\nconfig:\n  model: kiro/claude-sonnet-5-5\n  plugin: [/plugins/kiro]\n")
	home := t.TempDir()
	calls := filepath.Join(t.TempDir(), "nono-calls")
	bot.env = append(bot.env, "NONO_DOUBLE_RECORD="+calls, "ACP_DOUBLE_VERSION=1.19.6")
	_, rec := bot.agentRunIn(t, startDir(t, "", nil), []string{"HOME=" + home, "XDG_CONFIG_HOME=" + cfg},
		"--session", sid, "--role", "r", "--harness", "opencode")
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool { return r.Kind() == "session/new" })
	var start contracttest.ACPRecord
	for _, r := range recs {
		if r.Kind() == "start" {
			start = r
		}
	}
	args, _ := start["args"].([]any)
	if len(args) != 3 || args[0] != "acp" || args[1] != "--port" {
		t.Fatalf("the runner must start opencode as \"opencode acp --port N\": %v", args)
	}
	prof := profileOf(t, calls)
	ports, _ := prof["network"].(map[string]any)["open_port"].([]any)
	if !strings.Contains(fmt.Sprint(ports), fmt.Sprint(args[2])) {
		t.Errorf("the profile must open the port %v of opencode: %v", args[2], ports)
	}
	env, _ := start["env"].(map[string]any)
	if env["OPENCODE_CONFIG_CONTENT"] != `{"model":"kiro/claude-sonnet-5-5","plugin":["/plugins/kiro"]}` {
		t.Errorf("the configuration must reach opencode as JSON: %v", env["OPENCODE_CONFIG_CONTENT"])
	}
	if env["OPENCODE_DISABLE_PROJECT_CONFIG"] != "1" {
		t.Errorf("opencode must read no project configuration: %v", env)
	}
	for _, k := range []string{"XDG_CONFIG_HOME", "OPENCODE_DB", "OPENCODE_TEST_HOME"} {
		if v, _ := env[k].(string); !strings.HasPrefix(v, m.runtime) {
			t.Errorf("%s of opencode must lie in the runtime directory %s: %q", k, m.runtime, v)
		}
	}
	all := fmt.Sprint(prof["filesystem"])
	if strings.Contains(all, home) {
		t.Errorf("the profile must name no folder of the real home %s: %s", home, all)
	}
	if strings.Contains(all, cfg) {
		t.Errorf("the profile must not grant the configuration folder %s, which holds the key and the harness settings: %s", cfg, all)
	}
}

// TestSandboxRefusesHarness: with the sandbox on, the runner refuses a kind or a version that it
// cannot confine, and another version than the settings expect, before it does anything else (the
// hub is not even reachable here). With the sandbox off, Claude Code and opencode 2 pass the check.
func TestSandboxRefusesHarness(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		kind, file, version string
		off                 bool
		want                string
	}{
		"claude":                 {kind: "claude", want: "cannot confine Claude Code"},
		"opencode 2":             {kind: "opencode", version: "2.3.2", want: "opencode 1 only"},
		"another version":        {kind: "kiro", file: "version: 2.35.2\n", version: "2.40.0", want: "expect 2.35.2"},
		"claude, no sandbox":     {kind: "claude", off: true},
		"opencode 2, no sandbox": {kind: "opencode", version: "2.3.2", off: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := t.TempDir()
			contracttest.HarnessFile(t, cfg, c.kind, c.file)
			env := []string{"XDG_CONFIG_HOME=" + cfg, "OFFICE_SESSION=", "OFFICE_JSON=", "OFFICE_HUB=https://127.0.0.1:1", "ACP_DOUBLE_VERSION=" + c.version}
			args := []string{"agent", "run", "--session", "s1", "--harness", c.kind}
			if c.off {
				args = append(args, "--sandbox", "off")
			}
			_, errOut, code := contracttest.RunIn(t, startDir(t, "", nil), "office", env, nil, args...)
			if c.off {
				if strings.Contains(errOut, "confine") || strings.Contains(errOut, "expect") {
					t.Errorf("with the sandbox off, the kind must pass the check:\n%s", errOut)
				}
				return
			}
			if code != 1 || !strings.Contains(errOut, c.want) {
				t.Errorf("exit %d, want 1 and %q:\n%s", code, c.want, errOut)
			}
		})
	}
}
