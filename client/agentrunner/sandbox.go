package agentrunner

// The sandbox of the harness (dec-agent-sandbox). The runner starts the harness inside the tool
// nono, which the office does not ship. The runner names one version of nono and checks for it
// before it starts anything.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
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

// CheckAgent checks that the sandbox that was asked for is usable, and that the harness is one
// that the runner knows and, with the sandbox on, can confine (dec-agent-harness-kinds). The
// commands of the agent runner call it first.
func CheckAgent(ctx context.Context, sandbox string, h Harness) error {
	if _, err := requireSandbox(ctx, sandbox); err != nil {
		return err
	}
	return checkHarness(ctx, h, sandbox == SandboxNono)
}

// sandboxError is the error for a sandbox that cannot be used. problem says what is wrong.
func sandboxError(problem string) error {
	return fmt.Errorf("the sandbox needs nono %s, but %s.\n"+
		"Install nono %s from %s, then run this command again.\n"+
		"Do not turn the sandbox off on your own: that is the decision of the user, who can give --sandbox off or set agent.sandbox: off.",
		NonoVersion, problem, NonoVersion, nonoRelease)
}

// protectedName is the file name that the sandbox never grants to the harness, also inside a
// directory that it may write: the definition of a team agent and the profile of an agent have it
// (dec-agent-sandbox). On macOS the deny holds for files that are made later too. On Linux there is
// no such deny (see denyInsideGrant).
const protectedName = "*.protected.*"

// policy is what the sandbox lets the harness reach: the runner builds it for each run, and no
// definition of a team agent changes it (dec-team-agents). Everything else is denied, among it the
// credentials, the shell files and the history of the user (the groups that nono always applies).
type policy struct {
	// Write are directories with read and write access. Read are directories with read access.
	// ReadFiles are single files with read access.
	Write, Read, ReadFiles []string
	// Protect are directories in which no file with a protected name is granted.
	Protect []string
	// Domains are the hosts that the harness may reach, with every port. LoopbackPorts are the
	// ports on this computer that it may reach (the hub, when it runs here). With neither, the
	// network is closed.
	Domains       []string
	LoopbackPorts []int
	// DenyFolders are the folders of the project file (".office") that the harness may neither read
	// nor change: the next start of the runner reads the settings from them. They are denied whole,
	// also where they do not exist yet, so the harness can neither put one there nor move one away.
	DenyFolders []string
	// DenyUnsupported is set where the system cannot deny a path inside a folder that it grants
	// (Linux): the profile then has no deny rule at all, and the runner warns.
	DenyUnsupported bool
	// HarnessEnv are assignments that the harness gets (NAME=value), on top of its environment.
	HarnessEnv []string
	// WSL2Insecure is set on Windows Subsystem for Linux with a kernel older than 6.7: nono cannot
	// force the network rules there and refuses to run, unless the profile says that the runner
	// accepts this (the maintainer decided that the files are worth protecting, dec-agent-sandbox).
	WSL2Insecure bool
}

// harnessAccess is what a known harness needs from the folders of the user. The runner grants
// exactly this and nothing else of them: the login and the settings of the user stay readable, and
// only the places where the harness keeps its sessions are writable.
type harnessAccess struct {
	// Write are folders with read and write access. The runner makes them when they are missing, since
	// a harness that finds one missing makes it, and the sandbox would deny that.
	Write []string
	// Read are folders with read access. A folder that does not exist is left out.
	Read []string
	// NoAWS: the harness asks the AWS SDK for the files ~/.aws/config and ~/.aws/credentials but does
	// not need them. The runner points the SDK to two empty files of its own, so the harness finds no
	// keys of the user and nono has nothing to deny.
	NoAWS bool
}

// harnessAccessOf returns what a kind of harness needs from the folders of the user.
//
// Kiro (macOS, nono 0.82.0, with a real login, one run each): the data folder (the login lives
// there) works read-only; nono then denies one write to its database and Kiro goes on. The runner
// renews the login before each start, outside the sandbox (renewKiroLogin). ~/.kiro works read-only
// except for sessions/: without write access there, no session starts, because Kiro writes a lock
// file for each session. OPEN: Linux, and what else Kiro writes to sessions/.
//
// opencode needs nothing of the real home: in the sandbox it gets a private home in the runtime
// directory (opencodeSandboxEnv).
func harnessAccessOf(kind, home string) harnessAccess {
	if kind != HarnessKiro {
		return harnessAccess{}
	}
	data := filepath.Join(home, ".local", "share", "kiro-cli")
	if runtime.GOOS == "darwin" {
		data = filepath.Join(home, "Library", "Application Support", "kiro-cli")
	}
	return harnessAccess{Read: []string{data, filepath.Join(home, ".kiro")},
		Write: []string{filepath.Join(home, ".kiro", "sessions")}, NoAWS: true}
}

// platform names the operating system. A test sets OFFICE_PLATFORM, since the system of a test
// machine decides the outcome of the deny rules otherwise.
func platform() string {
	if p := os.Getenv("OFFICE_PLATFORM"); p != "" {
		return p
	}
	return runtime.GOOS
}

// denyInsideGrant reports whether the system can deny a path inside a folder that it grants. macOS
// can. On Linux, Landlock has no deny: nono refuses to start when a deny rule names an existing path
// inside a granted folder, and it enforces none for a path that does not exist yet.
func denyInsideGrant() bool { return platform() != "linux" }

// procDir is where the kernel tells its version. A test points OFFICE_PROC_DIR to a folder of its
// own, since the real one cannot say "WSL2" on the computer of a test.
func procDir() string {
	if d := os.Getenv("OFFICE_PROC_DIR"); d != "" {
		return d
	}
	return "/proc"
}

// wsl2Degraded reports whether the runner is on WSL2 with a kernel older than 6.7, where nono
// cannot force the network rules, and the kernel it found. The kernel names itself in
// <proc>/sys/kernel/osrelease, for example "6.6.87.2-microsoft-standard-WSL2".
func wsl2Degraded() (bool, string) {
	b, err := os.ReadFile(filepath.Join(procDir(), "sys", "kernel", "osrelease"))
	if err != nil {
		return false, ""
	}
	rel := strings.TrimSpace(string(b))
	low := strings.ToLower(rel)
	if !strings.Contains(low, "microsoft") || !strings.Contains(low, "wsl2") {
		return false, rel
	}
	var major, minor int
	if _, err := fmt.Sscanf(rel, "%d.%d", &major, &minor); err != nil {
		return true, rel // a kernel that names itself WSL2 and no version: assume the worst
	}
	return major < 6 || (major == 6 && minor < 7), rel
}

// emptyAWSFiles makes two empty files in the runtime directory and returns their paths. See
// harnessAccess.NoAWS.
func emptyAWSFiles(runtimeDir string) (config, credentials string, err error) {
	dir := filepath.Join(runtimeDir, "no-aws")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", fmt.Errorf("make the folder of the empty AWS files: %w", err)
	}
	config, credentials = filepath.Join(dir, "config"), filepath.Join(dir, "credentials")
	for _, f := range []string{config, credentials} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			return "", "", fmt.Errorf("write an empty AWS file: %w", err)
		}
	}
	return config, credentials, nil
}

// pathWithin reports whether path lies inside dir, with the links of both resolved (on macOS, /var
// is a link to /private/var).
func pathWithin(path, dir string) bool {
	resolve := func(p string) string {
		if a, err := filepath.Abs(p); err == nil {
			p = a
		}
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	rel, err := filepath.Rel(resolve(dir), resolve(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// harnessBinaries returns the program of the harness by its full path, and the file that its link
// points to. The harness must be able to read them. Where the program lies in a folder that nono
// does not grant (the folder ~/.local/bin on Linux, a temporary folder), nono cannot run it and
// says so only as "exit code 127".
func harnessBinaries(prog string) []string {
	path, err := exec.LookPath(prog)
	if err != nil {
		return nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	out := []string{path}
	if real, err := filepath.EvalSymlinks(path); err == nil && real != path {
		out = append(out, real)
	}
	return out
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
	// Kind is the kind of the harness (HarnessKiro, ...).
	Kind string
	// Ports are more ports on this computer that the harness may reach (the server of opencode).
	Ports []int
	// Allow and Read are the paths that the user adds in the settings of the agent launcher
	// (agent.sandbox-allow with write access, agent.sandbox-read without).
	Allow, Read []string
	// Start is the directory in which the runner was started: the next start there reads the project
	// file below it.
	Start string
	// Hub is the address of the hub. Hosts are the hosts that the user adds (agent.sandbox-hosts)
	// and the hosts of the remote MCP servers that the user configured.
	Hub   string
	Hosts []string
	Home  string
	Logf  func(string, ...any)
}

// buildPolicy makes the policy of a run. A path of the user that does not exist is left out with a
// warning: the sandbox would accept it without a word, and a typo would go unseen.
func buildPolicy(in sandboxInput) (policy, error) {
	var p policy
	p.Write = append(p.Write, in.Cwd, in.RuntimeDir)
	acc := harnessAccessOf(in.Kind, in.Home)
	for _, d := range acc.Write {
		if err := os.MkdirAll(d, 0o700); err != nil {
			in.Logf("warning: cannot make %s, the state directory of the harness: %v", d, err)
			continue
		}
		p.Write = append(p.Write, d)
	}
	for _, d := range acc.Read {
		if _, err := os.Stat(d); err == nil {
			p.Read = append(p.Read, d)
		}
	}
	if acc.NoAWS {
		cfg, creds, err := emptyAWSFiles(in.RuntimeDir)
		if err != nil {
			return p, err
		}
		p.HarnessEnv = append(p.HarnessEnv, "AWS_CONFIG_FILE="+cfg, "AWS_SHARED_CREDENTIALS_FILE="+creds)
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
	allow := existing(in.Allow, "agent.sandbox-allow")
	p.Write = append(p.Write, allow...)
	p.Read = append(p.Read, existing(in.Read, "agent.sandbox-read")...)
	// A protected name and the folder of the project file are denied where the harness works and where
	// the user lets it write. Where the system cannot deny inside a granted folder (Linux), the profile
	// has no deny rule and the runner warns.
	p.Protect = append([]string{in.Cwd}, allow...)
	for _, f := range in.Files {
		if f != "" {
			p.ReadFiles = append(p.ReadFiles, f)
		}
	}
	// The folder of the project file is denied in every folder that the harness may write, and in the
	// start directory when that lies inside one of them: a start there reads the settings from it.
	for _, d := range p.Protect {
		p.DenyFolders = append(p.DenyFolders, filepath.Join(d, ".office"))
	}
	if in.Start != "" {
		for _, d := range p.Protect {
			if pathWithin(in.Start, d) {
				p.DenyFolders = append(p.DenyFolders, filepath.Join(in.Start, ".office"))
				break
			}
		}
	}
	p.DenyUnsupported = !denyInsideGrant()
	domains, ports, err := networkOf(in.Hub, in.Hosts, in.Logf)
	if err != nil {
		return p, err
	}
	p.Domains, p.LoopbackPorts = domains, unique(append(ports, in.Ports...))
	p.Write, p.Read, p.ReadFiles, p.Protect = unique(p.Write), unique(p.Read), unique(p.ReadFiles), unique(p.Protect)
	p.DenyFolders = unique(p.DenyFolders)
	return p, nil
}

// networkOf returns what the harness may reach: the hub, the model services that the runner knows
// (sandboxhosts.go) and the hosts that the user names. A hub
// on this computer is a port, not a host: nono does not let a client reach the loopback address by
// a host name. A host of the user is a plain name that opens all its ports.
func networkOf(hub string, hosts []string, logf func(string, ...any)) (domains []string, ports []int, err error) {
	u, err := url.Parse(hub)
	if err != nil || u.Hostname() == "" {
		return nil, nil, fmt.Errorf("the address of the hub %q is not a URL with a host", hub)
	}
	host := u.Hostname()
	port, _ := strconv.Atoi(u.Port())
	if port == 0 {
		port = 443
		if u.Scheme == "http" {
			port = 80
		}
	}
	if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) {
		ports = append(ports, port)
	} else {
		domains = append(domains, host)
		if u.Port() != "" {
			logf("warning: the hub is at %s; the sandbox opens every port of %s, not only %s", hub, host, u.Port())
		}
	}
	for _, h := range hosts {
		if !validHost(h) {
			return nil, nil, fmt.Errorf("agent.sandbox-hosts: %q is not a host name; give a name such as api.example.com, *.example.com or api.*.example.com, without a scheme, a port or a path", h)
		}
		domains = append(domains, h)
	}
	// The hosts of the model services that the runner knows come in for every harness.
	domains = append(domains, modelHosts()...)
	return unique(domains), ports, nil
}

// profile returns the profile of nono for the policy. The profile always has the groups that deny
// the credentials, the shell files and the history of the user. With no host and no port, the
// network is closed; with a port on this computer and no host, it is closed except that port.
func (p policy) profile(name string) ([]byte, error) {
	fs := map[string]any{}
	set := func(k string, v []string) {
		if len(v) > 0 {
			fs[k] = v
		}
	}
	set("allow", p.Write)
	set("read", p.Read)
	set("read_file", p.ReadFiles)
	if !p.DenyUnsupported {
		var deny []string
		for _, d := range p.Protect {
			deny = append(deny, filepath.Join(d, "**", protectedName))
		}
		set("deny", append(deny, p.DenyFolders...))
	}
	netw := map[string]any{}
	if len(p.Domains) > 0 {
		netw["allow_domain"] = p.Domains
	} else {
		netw["block"] = true
	}
	if len(p.LoopbackPorts) > 0 {
		netw["open_port"] = p.LoopbackPorts
	}
	prof := map[string]any{
		"meta":       map[string]string{"name": name},
		"groups":     map[string]any{"include": []string{"deny_credentials", "deny_shell_configs", "deny_shell_history"}},
		"filesystem": fs,
		"network":    netw,
	}
	if p.WSL2Insecure {
		prof["security"] = map[string]any{"wsl2_proxy_policy": "insecure_proxy"}
	}
	return json.MarshalIndent(prof, "", "  ")
}

// unique returns the sorted list without doubles and empty entries.
func unique[T string | int](list []T) []T {
	seen := map[T]bool{}
	var out []T
	var zero T
	for _, s := range list {
		if s != zero && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// sandboxCommand returns the command that starts the harness inside the sandbox: nono with the
// profile, then the harness. nono needs the program of the harness by its full path. nono keeps
// the harness in its own process group, so the signals of Stop reach both.
func sandboxCommand(nono, profile string, harness []string) ([]string, error) {
	prog, err := exec.LookPath(harness[0])
	if err != nil {
		return nil, fmt.Errorf("start the harness %q: %w", harness[0], err)
	}
	if prog, err = filepath.Abs(prog); err != nil {
		return nil, err
	}
	// Not --silent: nono prints what it denied when the harness ends, and that goes to the log of the
	// runner, where the user can read it. nono writes to stderr, so the ACP traffic on stdout stays clean.
	return append([]string{nono, "run", "--profile", profile, "--", prog}, harness[1:]...), nil
}

// profilePath is the file of the profile of this run. It lies in the cache directory of the user,
// below no folder that the harness may use, so the harness can neither read nor change it. A deny
// rule would not do: on Linux, nono refuses to start when a deny rule lies inside a folder that it
// grants, and the runtime directory is such a folder.
func profilePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find the cache directory for the profile of the sandbox: %w", err)
	}
	return filepath.Join(dir, "agentic-office", "sandbox", fmt.Sprintf("sandbox-%d.json", os.Getpid())), nil
}

// startDir returns the directory in which the runner was started, or "".
func startDir() string {
	d, _ := os.Getwd()
	return d
}

// harnessCommand returns the command that starts the harness: the harness itself with the sandbox
// off, else nono around it with the profile of this run. The variables that the harness must not
// see (Harness.Unset) and the ones that the runner sets go through env, inside the sandbox. The runner writes the profile again at each start. The harness reads the key or the token of
// the agent, the certificate of the hub and the office program that it starts as MCP server, and
// writes the working directory and the runtime directory of the office.
func (o Options) harnessCommand(ctx context.Context, logf func(string, ...any)) ([]string, error) {
	h := o.Harness
	prog := h.program()
	if _, err := exec.LookPath(prog); err != nil {
		return nil, fmt.Errorf("start the harness %s %q: %w", h.Kind, prog, err)
	}
	var args, env []string
	if h.Config != "" {
		env = append(env, "OPENCODE_CONFIG_CONTENT="+h.Config)
	}
	var ports []int
	switch h.Kind {
	case HarnessKiro:
		args = []string{"acp"}
	case HarnessOpencode:
		args = []string{"acp"}
		if o.nono != "" {
			port, err := freePort()
			if err != nil {
				return nil, err
			}
			args = append(args, "--port", strconv.Itoa(port))
			ports = append(ports, port)
			priv, err := opencodeSandboxEnv(o.Config.RuntimeDir)
			if err != nil {
				return nil, err
			}
			env = append(env, priv...)
		}
	}
	if o.nono == "" {
		return withEnv(h.Unset, env, append([]string{prog}, args...)), nil
	}
	if h.Kind == HarnessKiro {
		if err := renewKiroLogin(ctx, h, logf); err != nil {
			return nil, err
		}
	}
	home, _ := os.UserHomeDir()
	var hosts []string
	hosts = append(hosts, o.SandboxHosts...)
	for _, m := range o.MCP {
		if m.URL == "" {
			continue
		}
		if u, err := url.Parse(m.URL); err == nil && u.Hostname() != "" && net.ParseIP(u.Hostname()) == nil && u.Hostname() != "localhost" {
			hosts = append(hosts, u.Hostname())
		}
	}
	p, err := buildPolicy(sandboxInput{Cwd: o.Cwd, RuntimeDir: o.Config.RuntimeDir,
		Files: append([]string{o.Config.KeyFile, o.Config.TokenFile, o.Config.CACert, o.Office}, harnessBinaries(prog)...),
		Start: startDir(), Kind: h.Kind, Ports: ports, Allow: o.SandboxAllow, Read: o.SandboxRead, Hub: o.Config.Hub, Hosts: hosts, Home: home, Logf: logf})
	if err != nil {
		return nil, err
	}
	if p.DenyUnsupported {
		logf("WARNING: on Linux, nono cannot keep the harness from reading or changing files inside the folders " +
			"that it may write. The files with \".protected.\" in their name (the definition of a team agent) and " +
			"the project file .office/config.yaml are NOT protected here: the agent can change its own definition " +
			"and the settings that the next start reads. Keep these files outside the working directory.")
	}
	if degraded, kernel := wsl2Degraded(); degraded {
		p.WSL2Insecure = true
		logf("WARNING: this is WSL2 with the kernel %s, older than 6.7. nono cannot force the network rules here: "+
			"the files of the harness are protected, but its NETWORK IS OPEN, and it can reach any host. "+
			"Update the kernel of WSL2 to 6.7 or newer to close the gap (wsl --update).", kernel)
	}
	data, err := p.profile("office-agent")
	if err != nil {
		return nil, err
	}
	file, err := profilePath()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, fmt.Errorf("make the folder of the profile of the sandbox: %w", err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return nil, fmt.Errorf("write the profile of the sandbox: %w", err)
	}
	cmd, err := sandboxCommand(o.nono, file, withEnv(h.Unset, append(env, p.HarnessEnv...), append([]string{prog}, args...)))
	if err != nil {
		return nil, err
	}
	logf("the harness %s runs in a sandbox (nono %s): write %s; read %s; files %s", h.Kind, NonoVersion,
		strings.Join(p.Write, ", "), strings.Join(p.Read, ", "), strings.Join(p.ReadFiles, ", "))
	logf("the sandbox network: %s", networkText(p))
	return cmd, nil
}

// withEnv puts env in front of the command when the harness must not see some variables of the
// runner, or gets some of its own: env -u NAME ... NAME=value ... program arguments.
func withEnv(unset, assignments, cmd []string) []string {
	if len(unset) == 0 && len(assignments) == 0 {
		return cmd
	}
	out := []string{"env"}
	for _, n := range unset {
		out = append(out, "-u", n)
	}
	out = append(out, assignments...)
	return append(out, cmd...)
}

// networkText says in one line what the harness may reach.
func networkText(p policy) string {
	var parts []string
	for _, port := range p.LoopbackPorts {
		parts = append(parts, "port "+strconv.Itoa(port)+" on this computer")
	}
	parts = append(parts, p.Domains...)
	return strings.Join(parts, ", ") + "; nothing else (a host that the harness needs and that is not here: agent.sandbox-hosts)"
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
		"(read and write) or agent.sandbox-read (read only), and a host in agent.sandbox-hosts, " +
		"in your configuration file. The log of the runner shows what nono denied"
}
