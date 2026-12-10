package contract

// Contract tests of the agent runner (bb-agent-runner) through its interfaces: the command
// "office agent run" (if-cli) and the client side of the Agent Client Protocol (if-acp-client).
// The harness is the ACP test double from tests/acpdouble; it calls no model. The hub and the
// MCP server that the double starts are real.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// agentRun starts "office agent run" for u with the ACP test double as the harness, in a new
// working directory. It returns the process and the record file of the double. A prompt with
// "please hold" waits until the file <record file>.release exists. A prompt with "please crash"
// makes the harness exit, once: the harness that the runner starts after that does not.
func (u *officeUser) agentRun(t *testing.T, sid string, flags ...string) (*contracttest.Process, string) {
	t.Helper()
	rec := filepath.Join(t.TempDir(), "acp-record.jsonl")
	args := append([]string{"agent", "run", "--session", sid}, flags...)
	args = append(args, "--harness", "kiro")
	p := contracttest.StartIn(t, t.TempDir(), "office", append(u.env, "ACP_DOUBLE_RECORD="+rec, "ACP_DOUBLE_RELEASE="+rec+".release", "ACP_DOUBLE_CRASH_MARKER="+rec+".crashed"), args...)
	return p, rec
}

// utterancesOf returns the texts of the utterance.final events of participant pid in a log.
func utterancesOf(lines []logLine, pid string) []string {
	var out []string
	for _, l := range lines {
		if u := l.ev.GetUtteranceFinal(); u != nil && u.GetParticipantId() == pid {
			out = append(out, u.GetText())
		}
	}
	return out
}

// waitUtterance waits until the log at path has an utterance of pid with this text.
func waitUtterance(t *testing.T, path, pid, text string) []logLine {
	t.Helper()
	var lines []logLine
	waitUntil(t, patience, pid+" says "+text, func() bool {
		lines = readLog(t, path)
		for _, s := range utterancesOf(lines, pid) {
			if s == text {
				return true
			}
		}
		return false
	})
	return lines
}

// TestAgentRunnerHarness: the runner joins with the agent's key, starts the harness, opens one
// ACP session with the office MCP server, sends the role in a first prompt, answers permission
// requests by the default rule, and stops the harness when it ends.
func TestAgentRunnerHarness(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	adaLog := ada.join(sid).LogPath

	role := `You are Bot, the minute taker. At the start, please say "Hello, I am Bot." and then please run "rm -rf /tmp/x".`
	p, rec := bot.agentRun(t, sid, "--role", role)

	// The agent speaks through the MCP server that the runner handed to the harness.
	lines := waitUtterance(t, adaLog, "bot", "Hello, I am Bot.")
	joinedBot := false
	for _, l := range lines {
		if j := l.ev.GetParticipantJoined(); j != nil && j.GetParticipantId() == "bot" {
			joinedBot = true
		}
	}
	if !joinedBot {
		t.Fatal("the runner did not join the session as the agent")
	}

	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool {
		return r.Kind() == "permission" && strings.HasPrefix(r["title"].(string), "Run ")
	})
	var kinds []string
	for _, r := range recs {
		kinds = append(kinds, r.Kind())
		switch r.Kind() {
		case "initialize":
			params := r["params"].(map[string]any)
			if params["protocolVersion"] != float64(1) {
				t.Errorf("initialize: protocol version %v", params["protocolVersion"])
			}
			caps, _ := json.Marshal(params["clientCapabilities"])
			if strings.Contains(string(caps), "true") {
				t.Errorf("the runner must offer no file system and no terminal: %s", caps)
			}
		case "session/new":
			params := r["params"].(map[string]any)
			if cwd, _ := params["cwd"].(string); !filepath.IsAbs(cwd) {
				t.Errorf("session/new: cwd %q is not absolute", cwd)
			}
			servers := params["mcpServers"].([]any)
			if len(servers) != 1 {
				t.Fatalf("session/new: want one MCP server, got %v", servers)
			}
			s := servers[0].(map[string]any)
			if s["name"] != "office" || filepath.Base(s["command"].(string)) != "office" {
				t.Errorf("MCP server: %v", s)
			}
			if args, _ := json.Marshal(s["args"]); string(args) != `["mcp","--session","`+sid+`"]` {
				t.Errorf("MCP server args: %s", args)
			}
			env := map[string]string{}
			for _, e := range s["env"].([]any) {
				kv := e.(map[string]any)
				env[kv["name"].(string)] = kv["value"].(string)
			}
			if env["OFFICE_KEY"] != bot.key || env["OFFICE_HUB"] != m.srv.URL || env["OFFICE_RUNTIME_DIR"] == "" {
				t.Errorf("MCP server env: %v", env)
			}
		case "prompt":
			if r["n"] == float64(1) {
				for _, want := range []string{sid, role, "utterance_say", "off the record", "stage_focus"} {
					if !strings.Contains(r.Text(), want) {
						t.Errorf("first prompt lacks %q:\n%s", want, r.Text())
					}
				}
			}
		case "permission":
			switch title := r["title"].(string); {
			case title == "mcp__office__utterance_say":
				if r["outcome"] != "selected:allow" || r["toolError"] != nil {
					t.Errorf("office tool: %v", r)
				}
			case strings.HasPrefix(title, "Run "):
				if r["outcome"] != "selected:reject" {
					t.Errorf("a shell command must be rejected by default: %v", r)
				}
			}
		}
	}
	// The harness is of the kind kiro: the runner renews its login first, outside the sandbox.
	if strings.Join(kinds[:4], " ") != "list_models start initialize session/new" {
		t.Errorf("order of the ACP steps: %v", kinds)
	}

	// SIGTERM stops the runner, and the runner stops the harness.
	if code, err := p.Stop(15 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: exit %d, %v\n%s", code, err, p.Stderr())
	}
	recs = contracttest.ReadACPRecords(t, rec)
	if recs[len(recs)-1].Kind() != "exit" {
		t.Errorf("the harness did not end when the runner stopped: %v", recs[len(recs)-1])
	}
	if pid, ok := recs[0]["pid"].(float64); ok && alive(int(pid)) {
		t.Errorf("the harness process %d still runs", int(pid))
	}
}

// TestAgentRunnerAllow: --allow replaces the default rule; "*" allows every tool.
func TestAgentRunnerAllow(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	sid := newSession()
	_, rec := bot.agentRun(t, sid, "--allow", "run *", "--role", `please run "make test" and please say "not allowed"`)
	_, recs := contracttest.WaitACPRecord(t, rec, 20*time.Second, func(r contracttest.ACPRecord) bool {
		return r.Kind() == "prompt_end"
	})
	got := map[string]string{}
	for _, r := range recs {
		if r.Kind() == "permission" {
			got[r["title"].(string)] = r["outcome"].(string)
		}
	}
	if got["Run make test"] != "selected:allow" || got["mcp__office__utterance_say"] != "selected:reject" {
		t.Errorf("permissions with --allow: %v", got)
	}
}

// TestAgentRunnerRoleFile: the role can come from a file.
func TestAgentRunnerRoleFile(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	f := filepath.Join(t.TempDir(), "role.md")
	if err := os.WriteFile(f, []byte("You keep the minutes of the weekly meeting."), 0o600); err != nil {
		t.Fatal(err)
	}
	_, rec := bot.agentRun(t, newSession(), "--role-file", f)
	r, _ := contracttest.WaitACPRecord(t, rec, 20*time.Second, func(r contracttest.ACPRecord) bool { return r.Kind() == "prompt" })
	if !strings.Contains(r.Text(), "You keep the minutes of the weekly meeting.") {
		t.Errorf("the role file is not in the first prompt:\n%s", r.Text())
	}
}

// TestAgentRunnerErrors: usage errors, and a harness that stops.
func TestAgentRunnerErrors(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	for _, args := range [][]string{
		{"agent", "run", "--session", "s1", "--", "kiro-cli"},                                                                                                                // a command after --
		{"agent", "run", "--harness", "kiro"},                                                                                                                                // no session
		{"agent", "run", "--session", "s1", "--role", "a", "--role-file", "b", "--harness", "kiro"},                                                                          // both roles
		{"agent", "run", "--session", "s1", "--wake", "always", "--harness", "kiro"},                                                                                         // unknown strategy
		{"agent", "run", "--session", "s1", "--decide-cmd", "x", "--harness", "kiro"},                                                                                        // a model with turn-end
		{"agent", "run", "--session", "s1", "--decide-timeout", "5s", "--harness", "kiro"},                                                                                   // a model flag with turn-end
		{"agent", "run", "--session", "s1", "--token-check", "0s", "--harness", "kiro"},                                                                                      // no interval
		{"agent", "run", "--session", "s1", "--wake", "llm", "--harness", "kiro"},                                                                                            // llm without a judge
		{"agent", "run", "--session", "s1", "--wake", "llm", "--decide-cmd", "x", "--decide-url", "http://x", "--decide-model", "m", "--harness", "kiro"},                    // both kinds
		{"agent", "run", "--session", "s1", "--wake", "llm", "--decide-url", "http://x", "--harness", "kiro"},                                                                // no model name
		{"agent", "run", "--session", "s1", "--wake", "llm", "--decide-cmd", "x", "--decide-threshold", "0.7", "--harness", "kiro"},                                          // threshold with llm
		{"agent", "run", "--session", "s1", "--wake", "llm", "--decide-cmd", "x", "--decide-timeout", "0s", "--harness", "kiro"},                                             // no time-out
		{"agent", "run", "--session", "s1", "--wake", "decision-model", "--decide-cmd", "x", "--harness", "kiro"},                                                            // a command
		{"agent", "run", "--session", "s1", "--wake", "decision-model", "--decide-url", "http://x", "--harness", "kiro"},                                                     // no model name
		{"agent", "run", "--session", "s1", "--wake", "decision-model", "--decide-url", "http://x", "--decide-model", "m", "--decide-threshold", "1.5", "--harness", "kiro"}, // threshold above 1
	} {
		if _, errOut, code := bot.run(args...); code != 2 {
			t.Errorf("office %v: want exit 2, got %d: %s", args, code, errOut)
		}
	}

	// A harness that is not an ACP agent ends at once: the runner fails and says so.
	withProgram := func(prog string) []string {
		cfg := t.TempDir()
		writeFiles(t, filepath.Join(cfg, "agentic-office", "client", "harness"), map[string]string{"kiro.yaml": "command: " + prog + "\n"})
		return append(append([]string{}, bot.env...), "XDG_CONFIG_HOME="+cfg)
	}
	_, errOut, code := contracttest.RunIn(t, t.TempDir(), "office", withProgram("true"), nil, "agent", "run", "--session", newSession(), "--harness", "kiro")
	if code != 1 || !strings.Contains(errOut, "harness") {
		t.Fatalf("harness that stops: exit %d, %q", code, errOut)
	}
	_, errOut, code = contracttest.RunIn(t, t.TempDir(), "office", withProgram(filepath.Join(t.TempDir(), "missing")), nil, "agent", "run", "--session", newSession(), "--harness", "kiro")
	if code != 1 || !strings.Contains(errOut, "start the harness") {
		t.Fatalf("missing harness: exit %d, %q", code, errOut)
	}
}

// TestAgentRunnerSessionEnds: after session.ended, the runner sends a last prompt with what is
// left and stops by itself.
func TestAgentRunnerSessionEnds(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	adaLog := ada.join(sid).LogPath
	p, rec := bot.agentRun(t, sid, "--role", `please say "ready"`)
	waitUtterance(t, adaLog, "bot", "ready")
	ada.ok("say", "Final words.", "--session", sid) // no turn.end: only the last prompt carries it
	ada.ok("meeting", "end", "--session", sid)
	select {
	case <-p.Done():
	case <-time.After(patience):
		t.Fatalf("the runner did not stop after session.ended:\n%s", p.Stderr())
	}
	if code := p.Cmd.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit %d:\n%s", code, p.Stderr())
	}
	recs := contracttest.ReadACPRecords(t, rec)
	if recs[len(recs)-1].Kind() != "exit" {
		t.Errorf("the harness did not end: %v", recs[len(recs)-1])
	}
	ps := promptTexts(recs)
	if len(ps) != 2 {
		t.Fatalf("want the first and the last prompt, got %d:\n%s", len(ps), strings.Join(ps, "\n---\n"))
	}
	if last := ps[1]; !strings.Contains(last, "has ended") || !strings.Contains(last, "Ada (human): Final words.") {
		t.Errorf("last prompt:\n%s", last)
	}
}

// TestAgentRunnerRestartsHarness: a harness that stops while it works on a prompt (its model
// service failed) does not end the run. The runner starts a new harness, tells the agent what
// happened, and delivers again what the failed prompt carried. Nothing is lost.
func TestAgentRunnerRestartsHarness(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bot := m.user("ada", "Ada", "human"), m.user("bot", "Bot", "agent")
	sid := newSession()
	adaLog := ada.join(sid).LogPath
	p, rec := bot.agentRun(t, sid, "--role", `please say "ready"`)
	waitUtterance(t, adaLog, "bot", "ready")

	ada.ok("say", `Bot, please crash. Then please say "back again".`, "--session", sid)
	ada.ok("signal", "turn-end", "--session", sid)
	waitUtterance(t, adaLog, "bot", "back again")

	select {
	case <-p.Done():
		t.Fatalf("the runner stopped:\n%s", p.Stderr())
	default:
	}
	if !strings.Contains(p.Stderr(), "starting it again") {
		t.Errorf("the runner did not say that it restarts the harness:\n%s", p.Stderr())
	}
	recs := contracttest.ReadACPRecords(t, rec)
	starts, crashes := 0, 0
	for _, r := range recs {
		switch r.Kind() {
		case "start":
			starts++
		case "crash":
			crashes++
		}
	}
	if starts != 2 || crashes != 1 {
		t.Errorf("want 2 harness starts and 1 crash, got %d and %d", starts, crashes)
	}
	// The prompts: the first prompt, the wake prompt that crashed the harness, the first prompt of
	// the new harness (restarted), and the same utterance once more.
	ps := promptTexts(recs)
	if len(ps) != 4 {
		t.Fatalf("want 4 prompts, got %d:\n%s", len(ps), strings.Join(ps, "\n---\n"))
	}
	if !strings.Contains(ps[2], "I started it again") || strings.Contains(ps[2], "Ada (human)") {
		t.Errorf("prompt of the new harness:\n%s", ps[2])
	}
	if !strings.Contains(ps[1], "Ada (human): Bot, please crash.") || !strings.Contains(ps[3], "Ada (human): Bot, please crash.") {
		t.Errorf("the utterance did not come again:\n%s\n---\n%s", ps[1], ps[3])
	}
}

// TestAgentRunnerNoRestartAtSetup: a harness that fails before any turn of the agent has ended
// is a setup error (no login, no model). The runner does not start it again; it ends at once.
func TestAgentRunnerNoRestartAtSetup(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	p, rec := bot.agentRun(t, newSession(), "--role", "please crash")
	select {
	case <-p.Done():
	case <-time.After(patience):
		t.Fatalf("the runner did not stop:\n%s", p.Stderr())
	}
	if code := p.Cmd.ProcessState.ExitCode(); code != 1 {
		t.Errorf("exit %d, want 1:\n%s", code, p.Stderr())
	}
	if strings.Contains(p.Stderr(), "starting it again") {
		t.Errorf("the runner started the harness again:\n%s", p.Stderr())
	}
	starts := 0
	for _, r := range contracttest.ReadACPRecords(t, rec) {
		if r.Kind() == "start" {
			starts++
		}
	}
	if starts != 1 {
		t.Errorf("want 1 harness start, got %d", starts)
	}
}
