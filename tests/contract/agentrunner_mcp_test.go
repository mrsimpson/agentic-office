package contract

// Contract tests of the extra MCP servers and the startup command of the agent runner
// (bb-agent-runner, dec-agent-mcp-servers). The runner knows no product: the tests use a
// made-up server "knowledge" and a shell command. The harness is the ACP test double, which
// records the session/new request.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// mcpServersOf returns the mcpServers of the session/new request that the test double recorded,
// by name.
func mcpServersOf(t *testing.T, rec string) map[string]map[string]any {
	t.Helper()
	r, _ := contracttest.WaitACPRecord(t, rec, 20*time.Second, func(r contracttest.ACPRecord) bool { return r.Kind() == "session/new" })
	params, _ := r["params"].(map[string]any)
	list, _ := params["mcpServers"].([]any)
	out := map[string]map[string]any{}
	for _, e := range list {
		s, _ := e.(map[string]any)
		name, _ := s["name"].(string)
		out[name] = s
	}
	return out
}

// envOf returns the env or headers of a server as a mapping.
func envOf(s map[string]any, key string) map[string]string {
	out := map[string]string{}
	list, _ := s[key].([]any)
	for _, e := range list {
		m, _ := e.(map[string]any)
		out[m["name"].(string)], _ = m["value"].(string)
	}
	return out
}

// runConfigured runs the agent of bot in start with the given extra environment until its first
// prompt has ended and stops it. It returns the record file and the log of the runner.
func runConfigured(t *testing.T, bot *officeUser, start string, env []string) (string, string) {
	t.Helper()
	p, rec := bot.agentRunIn(t, start, env, "--session", newSession(), "--role", "You keep the minutes.", "--", contracttest.ACPDouble(t))
	waitPromptEnd(t, rec, 1)
	if code, err := p.Stop(15 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: exit %d, %v\n%s", code, err, p.Stderr())
	}
	return rec, p.Stderr()
}

// TestAgentMCPServers: the servers of agent.mcp reach the harness in session/new next to the
// office server, in the form of ACP. A value ${NAME} comes from the environment of the runner.
// A remote server reaches a harness that announces HTTP.
func TestAgentMCPServers(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	start := startDir(t, `agent:
  mcp:
    knowledge:
      command: npx
      args: ["-y", "@codemcp/knowledge"]
      env:
        KNOWLEDGE_SUBDIR: docs-knowledge
        TOKEN: ${KNOWLEDGE_TOKEN}
    wiki:
      type: http
      url: https://wiki.example.org/mcp
      headers:
        Authorization: ${WIKI_AUTH}
`, nil)
	rec, _ := runConfigured(t, bot, start, []string{"ACP_DOUBLE_MCP_HTTP=1", "KNOWLEDGE_TOKEN=t0ken", "WIKI_AUTH=Bearer abc"})
	servers := mcpServersOf(t, rec)
	if len(servers) != 3 || servers["office"] == nil {
		t.Fatalf("want office, knowledge and wiki, got %v", servers)
	}
	k := servers["knowledge"]
	if k["command"] != "npx" || strings.Join(strSlice(k["args"]), " ") != "-y @codemcp/knowledge" {
		t.Errorf("knowledge: %v", k)
	}
	if e := envOf(k, "env"); e["KNOWLEDGE_SUBDIR"] != "docs-knowledge" || e["TOKEN"] != "t0ken" {
		t.Errorf("knowledge env: %v", e)
	}
	w := servers["wiki"]
	if w["type"] != "http" || w["url"] != "https://wiki.example.org/mcp" || envOf(w, "headers")["Authorization"] != "Bearer abc" {
		t.Errorf("wiki: %v", w)
	}
}

func strSlice(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, e := range l {
		out = append(out, e.(string))
	}
	return out
}

// TestAgentMCPServerWithoutTransport: a harness that does not announce HTTP does not get a
// remote server. The runner warns and the run goes on with the other servers.
func TestAgentMCPServerWithoutTransport(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	start := startDir(t, "agent:\n  mcp:\n    wiki:\n      type: http\n      url: https://wiki.example.org/mcp\n    knowledge:\n      command: npx\n", nil)
	rec, stderr := runConfigured(t, bot, start, nil)
	servers := mcpServersOf(t, rec)
	if servers["wiki"] != nil || servers["knowledge"] == nil || servers["office"] == nil {
		t.Errorf("servers: %v", servers)
	}
	if !strings.Contains(stderr, "does not support MCP servers over HTTP") || !strings.Contains(stderr, `"wiki"`) {
		t.Errorf("no warning about the remote server:\n%s", stderr)
	}
}

// TestAgentMCPConfigErrors: an entry that is wrong stops the command with exit code 2 and names
// the key. A reference to a variable that is not set is an error. No secret is printed.
func TestAgentMCPConfigErrors(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ file, want string }{
		{"agent:\n  mcp:\n    office:\n      command: x\n", `the name "office" is reserved`},
		{"agent:\n  mcp:\n    k: {}\n", "the MCP server k of agent.mcp needs a command"},
		{"agent:\n  mcp:\n    k:\n      type: ftp\n      url: x\n", `want stdio, http or sse, got "ftp"`},
		{"agent:\n  mcp:\n    k:\n      url: https://x\n", "a remote server needs the key type"},
		{"agent:\n  mcp:\n    k:\n      type: http\n", "a remote MCP server needs a url"},
		{"agent:\n  mcp:\n    k:\n      type: sse\n      url: https://x\n      command: y\n", "a remote MCP server has a url"},
		{"agent:\n  mcp:\n    k:\n      command: y\n      headers: {A: b}\n", "a local MCP server has a command"},
		{"agent:\n  mcp:\n    k:\n      command: y\n      env:\n        A: ${NOT_SET_ANYWHERE}\n", "the environment variable NOT_SET_ANYWHERE is not set"},
		{"agent:\n  mcp:\n    k:\n      command: y\n      env:\n        A: 5\n", "key agent.mcp.k.env.A: want a text"},
		{"agent:\n  mcp:\n    k:\n      command: y\n      cwd: /x\n", "unknown key agent.mcp.k.cwd"},
		{"agent:\n  startup: [a]\n  startup-timeout: 0s\n", "key agent.startup-timeout: want a positive duration"},
	} {
		start := startDir(t, c.file, nil)
		env := []string{"XDG_CONFIG_HOME=" + t.TempDir(), "OFFICE_SESSION=", "OFFICE_JSON=", "NOT_SET_ANYWHERE="}
		_, errOut, code := contracttest.RunIn(t, start, "office", env, nil, "agent", "run", "--session", "s1", "--", "true")
		if code != 2 || !strings.Contains(errOut, c.want) {
			t.Errorf("%q: exit %d, want %q in %q", c.file, code, c.want, errOut)
		}
	}
}

// TestConfigShowMCP: "office config show" lists the keys of agent.mcp and agent.startup with
// their source.
func TestConfigShowMCP(t *testing.T) {
	t.Parallel()
	start := startDir(t, "agent:\n  startup: [sh, -c, \"echo hi\"]\n  mcp:\n    knowledge:\n      command: npx\n      env:\n        A: ${B}\n", nil)
	out, errOut, code := contracttest.RunIn(t, start, "office", []string{"XDG_CONFIG_HOME=" + t.TempDir(), "OFFICE_SESSION=", "OFFICE_JSON="}, nil, "config", "show")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, s := range []string{"agent.mcp.knowledge.command", `"npx"`, "agent.mcp.knowledge.env", "agent.startup", `"sh", "-c", "echo hi"`, "agent.startup-timeout", "2m0s"} {
		if !strings.Contains(out, s) {
			t.Errorf("config show lacks %q:\n%s", s, out)
		}
	}
}

// TestAgentStartup: the startup command runs once in the working directory, and ends before the
// harness starts.
func TestAgentStartup(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	work := t.TempDir()
	start := startDir(t, `agent:
  startup:
    - sh
    - -c
    - |
      pwd > startup-cwd
      if [ -e "$ACP_DOUBLE_RECORD" ]; then echo late > startup-order; else echo before > startup-order; fi
      echo "hello from startup"
`, nil)
	p, rec := bot.agentRunIn(t, start, nil, "--session", newSession(), "--cwd", work, "--role", "r", "--", contracttest.ACPDouble(t))
	waitPromptEnd(t, rec, 1)
	if code, err := p.Stop(15 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: exit %d, %v\n%s", code, err, p.Stderr())
	}
	if b, _ := os.ReadFile(filepath.Join(work, "startup-order")); strings.TrimSpace(string(b)) != "before" {
		t.Errorf("the startup command must end before the harness starts: %q", b)
	}
	want, _ := filepath.EvalSymlinks(work)
	if b, _ := os.ReadFile(filepath.Join(work, "startup-cwd")); !samePath(strings.TrimSpace(string(b)), want) {
		t.Errorf("the startup command ran in %q, want %q", b, want)
	}
	if !strings.Contains(p.Stderr(), "hello from startup") {
		t.Errorf("the output of the startup command is not in the log:\n%s", p.Stderr())
	}
}

func samePath(a, b string) bool {
	x, _ := filepath.EvalSymlinks(a)
	y, _ := filepath.EvalSymlinks(b)
	return x != "" && x == y
}

// TestAgentStartupFails: a startup command that fails, or that does not end within its timeout,
// is a warning. The harness starts anyway.
func TestAgentStartupFails(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	for _, c := range []struct{ file, want string }{
		{"agent:\n  startup: [sh, -c, \"echo oops >&2; exit 3\"]\n", "the startup command failed"},
		{"agent:\n  startup: [\"/nonexistent/command\"]\n", "the startup command failed"},
		{"agent:\n  startup: [sh, -c, \"sleep 60\"]\n  startup-timeout: 300ms\n", "did not end within 300ms"},
	} {
		_, stderr := runConfigured(t, bot, startDir(t, c.file, nil), nil)
		if !strings.Contains(stderr, c.want) || !strings.Contains(stderr, "starting the harness anyway") {
			t.Errorf("%q: want %q in the log:\n%s", c.file, c.want, stderr)
		}
	}
}
