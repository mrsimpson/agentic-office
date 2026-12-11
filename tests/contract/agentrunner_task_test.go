package contract

// Contract tests of the one-task mode of the agent runner (dec-agent-task-mode): "office agent
// run --task" without a session. The harness is the ACP test double. The hub and the MCP server
// that the double starts are real. The tests check what the runner does, never how long it takes.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// agentTask runs "office agent run" for u with the ACP test double as the harness, in a new
// working directory, and waits for it to end. It returns stderr, the exit code and the record file
// of the double.
func (u *officeUser) agentTask(t *testing.T, flags ...string) (string, int, string) {
	t.Helper()
	rec := filepath.Join(t.TempDir(), "acp-record.jsonl")
	args := append(append([]string{"agent", "run"}, flags...), "--harness", "kiro")
	_, errOut, code := contracttest.RunIn(t, t.TempDir(), "office", append(u.env, "ACP_DOUBLE_RECORD="+rec), nil, args...)
	return errOut, code, rec
}

// kinds returns the records of kind k.
func kinds(recs []contracttest.ACPRecord, k string) []contracttest.ACPRecord {
	var out []contracttest.ACPRecord
	for _, r := range recs {
		if r.Kind() == k {
			out = append(out, r)
		}
	}
	return out
}

// A run with a task has no session: the harness gets one prompt with the role and the task, one ACP
// session with the office MCP server started without a session, and the skills. The runner ends
// with exit code 0 after the turn and stops the harness and its process group.
func TestAgentTaskRun(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	curator := m.user("curator", "Curator", "agent")

	errOut, code, rec := curator.agentTask(t, "--role", "You curate the wiki.",
		"--task", `Ingest the queue. please call whoami {} and please say "nobody hears this"`)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	recs := contracttest.ReadACPRecords(t, rec)

	prompts := kinds(recs, "prompt")
	if len(prompts) != 1 {
		t.Fatalf("want one prompt, got %d", len(prompts))
	}
	text := prompts[0].Text()
	for _, want := range []string{"You curate the wiki.", "Ingest the queue."} {
		if !strings.Contains(text, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, text)
		}
	}
	for _, not := range []string{"meeting_join", "utterance_say", "hand_raise", "local log"} {
		if strings.Contains(text, not) {
			t.Errorf("the prompt of a task holds instructions for a meeting (%q):\n%s", not, text)
		}
	}

	// One ACP session; the MCP server "office" has no session.
	news := kinds(recs, "session/new")
	if len(news) != 1 {
		t.Fatalf("want one ACP session, got %d", len(news))
	}
	srv := news[0]["params"].(map[string]any)["mcpServers"].([]any)[0].(map[string]any)
	args := srv["args"].([]any)
	if srv["name"] != "office" || len(args) != 1 || args[0] != "mcp" {
		t.Errorf("the MCP server: %v", srv)
	}
	for _, e := range srv["env"].([]any) {
		if kv := e.(map[string]any); kv["name"] == "OFFICE_SESSION" && kv["value"] != "" {
			t.Errorf("the MCP server has a session: %v", kv)
		}
	}
	if cwd, _ := news[0]["params"].(map[string]any)["cwd"].(string); cwd == "" {
		t.Error("no working directory")
	} else if _, err := os.Stat(filepath.Join(cwd, ".agent", "skills", "office-memory")); err != nil {
		t.Errorf("the skills reached the harness: %v", err)
	}

	// An office tool without a session works, a tool that needs a session says so.
	var whoami, say contracttest.ACPRecord
	for _, p := range kinds(recs, "permission") {
		switch {
		case strings.HasSuffix(p["title"].(string), "whoami"):
			whoami = p
		case strings.HasSuffix(p["title"].(string), "utterance_say"):
			say = p
		}
	}
	if r, _ := whoami["toolResult"].(string); !strings.Contains(r, `"curator"`) {
		t.Errorf("whoami without a session: %v", whoami)
	}
	if e, _ := say["toolError"].(string); !strings.Contains(e, "session") {
		t.Errorf("utterance_say without a session: %v", say)
	}

	// No session: the hub knows none, and nothing of the runner stays behind.
	if out, _, c := curator.run("session", "list"); c != 0 || strings.Contains(out, "double-session") {
		t.Errorf("session list: %d %q", c, out)
	}
	// The harness ended with its stdin and its process group.
	start := kinds(recs, "start")
	if len(start) != 1 || len(kinds(recs, "exit")) != 1 {
		t.Fatalf("the harness started %d times and exited %d times", len(start), len(kinds(recs, "exit")))
	}
	if pid := int(start[0]["pid"].(float64)); syscall.Kill(pid, 0) == nil {
		t.Errorf("the harness %d is still running", pid)
	}
}

// --task-file reads the task from a file.
func TestAgentTaskFile(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	curator := m.user("curator", "Curator", "agent")
	file := filepath.Join(t.TempDir(), "task.md")
	if err := os.WriteFile(file, []byte("Lint the wiki pages.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	errOut, code, rec := curator.agentTask(t, "--task-file", file)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	prompts := kinds(contracttest.ReadACPRecords(t, rec), "prompt")
	if len(prompts) != 1 || !strings.Contains(prompts[0].Text(), "Lint the wiki pages.") {
		t.Errorf("prompts: %v", prompts)
	}
	_, code, _ = curator.agentTask(t, "--task-file", filepath.Join(t.TempDir(), "missing.md"))
	if code == 0 {
		t.Error("a missing task file must fail")
	}
}

// A harness that crashes during the task ends the run with a non-zero exit code, and the runner
// does not start it again.
func TestAgentTaskHarnessCrash(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	curator := m.user("curator", "Curator", "agent")
	errOut, code, rec := curator.agentTask(t, "--task", "Do it. please crash")
	if code == 0 || !strings.Contains(errOut, "harness stopped") {
		t.Fatalf("a crash: exit %d\n%s", code, errOut)
	}
	if n := len(kinds(contracttest.ReadACPRecords(t, rec), "start")); n != 1 {
		t.Errorf("the harness was started %d times", n)
	}
}

// A run without a session refuses the options that need a session, and the options that exclude
// each other.
func TestAgentTaskRefusals(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	curator := m.user("curator", "Curator", "agent")
	for name, c := range map[string]struct {
		flags []string
		want  string
	}{
		"session":      {[]string{"--task", "x", "--session", "weekly"}, "--task and --session exclude each other"},
		"session file": {[]string{"--task-file", "x.md", "--session", "weekly"}, "exclude each other"},
		"both":         {[]string{"--task", "x", "--task-file", "x.md"}, "--task or --task-file"},
		"wake":         {[]string{"--task", "x", "--wake", "llm"}, "--wake does not go with --task"},
		"decide":       {[]string{"--task", "x", "--decide-model", "m"}, "--decide-model does not go with --task"},
		"empty":        {[]string{"--task", "  "}, "task is empty"},
	} {
		t.Run(name, func(t *testing.T) {
			errOut, code, rec := curator.agentTask(t, c.flags...)
			if code != 2 || !strings.Contains(errOut, c.want) {
				t.Errorf("exit %d, want 2 and %q:\n%s", code, c.want, errOut)
			}
			if len(contracttest.ReadACPRecords(t, rec)) != 0 {
				t.Error("the harness was started")
			}
		})
	}
	// The session of the environment is no conflict: it has no meaning for a task.
	errOut, code, _ := curator.agentTask(t, "--task", "x", "--tenant", "default")
	if code == 2 {
		t.Errorf("a plain task: %s", errOut)
	}
}

// A member runs a team agent once without a session. The token names the agent, the agent launcher
// and the confirmed version: what the agent writes carries them, as in a meeting. The harness gets
// a token file and never the key.
func TestAgentTaskTeamAgent(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bob := m.user("ada", "Ada", "human"), m.user("bob", "Bob", "human")
	ada.ok("team-agent", "create", "curator", "--name", "Curator")
	adaActor := ada.actorOf(t)
	p := newPusher(t, m.srv, adaActor, "Ada", contracttest.DefaultTenant)
	p.commitFile("agents/curator.protected.yaml", "schema: office.agent.v1\nrole: |\n  You curate the wiki.\nallow: [fetch]\n")
	p.mustPush()
	version := definitionVersion(t, adaActor, "curator")

	// The definition must be confirmed, as for a meeting.
	_, errOut, code := bob.run("agent", "run", "--task", "x", "--team-agent", "curator", "--harness", "kiro")
	if code == 0 || !strings.Contains(errOut, version) {
		t.Fatalf("a definition that is not confirmed: exit %d\n%s", code, errOut)
	}

	errOut, code, rec := bob.agentTask(t, "--team-agent", "curator", "--confirm", version,
		"--allow", "mcp__office__document_*", "--task", `Write the page. please call document_create {"path":"documents/curated.md","content":"# Curated\n"}`)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	recs := contracttest.ReadACPRecords(t, rec)
	if prompts := kinds(recs, "prompt"); len(prompts) != 1 || !strings.Contains(prompts[0].Text(), "You curate the wiki.") {
		t.Errorf("the role of the definition did not reach the harness: %v", prompts)
	}
	env := map[string]string{}
	for _, e := range kinds(recs, "session/new")[0]["params"].(map[string]any)["mcpServers"].([]any)[0].(map[string]any)["env"].([]any) {
		kv := e.(map[string]any)
		env[kv["name"].(string)] = kv["value"].(string)
	}
	if env["OFFICE_KEY"] != "" || env["OFFICE_TOKEN_FILE"] == "" {
		t.Errorf("the harness must get a token file and no key: %v", env)
	}
	if _, err := os.Stat(env["OFFICE_TOKEN_FILE"]); err == nil {
		t.Error("the token file stays behind")
	}

	// The commit of the document names the agent, its launcher and the version.
	author := contracttest.Git(t, m.srv.ArchiveDir(), "log", "-1", "--format=%an", "main", "--", "documents/curated.md")
	if !strings.Contains(author, "Curator") || !strings.Contains(author, "Bob") || !strings.Contains(author, version[:12]) {
		t.Errorf("the author of the page: %q (version %s)", author, version)
	}
}

// The default permission rule allows every office tool, the tools for documents included: a
// researcher reads the wiki and a curator writes its pages without an --allow option.
func TestAgentTaskDefaultRuleAllowsDocumentTools(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bob := m.user("bob", "Bob", "human")
	errOut, code, _ := bob.agentTask(t, "--role", "You curate the wiki.",
		"--task", `Write the page. please call document_create {"path":"documents/default-rule.md","content":"# Default rule\n"}`)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	files := contracttest.Git(t, m.srv.ArchiveDir(), "ls-tree", "-r", "--name-only", "main")
	if !strings.Contains(files, "documents/default-rule.md") {
		t.Errorf("the page was not written with the default rule:\n%s\n%s", files, errOut)
	}
}

// A run with a task has no wake strategy, so a user file with a decision model and a key-env whose
// variable is not set does not stop it.
func TestAgentTaskNeedsNoWakeKey(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	curator := m.user("curator", "Curator", "agent")
	home := userConfig(t, "agent:\n  wake:\n    strategy: decision-model\n    url: http://127.0.0.1:1/v1/systemone\n    model: jev-1.14.0\n    key-env: MY_DECIDE_KEY\n", nil)
	rec := filepath.Join(t.TempDir(), "acp-record.jsonl")
	env := append(append([]string(nil), curator.env...), "XDG_CONFIG_HOME="+home, "MY_DECIDE_KEY=", "ACP_DOUBLE_RECORD="+rec)
	_, errOut, code := contracttest.RunIn(t, t.TempDir(), "office", env, nil, "agent", "run", "--task", "Lint the wiki.", "--harness", "kiro")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, errOut)
	}
	if len(kinds(contracttest.ReadACPRecords(t, rec), "prompt")) != 1 {
		t.Error("the task did not reach the harness")
	}
}

// The default permission rule allows every tool that the office MCP server offers: a new tool must
// not be rejected because the rule does not know its name.
func TestAgentTaskDefaultRuleAllowsEveryOfficeTool(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	curator := m.user("curator", "Curator", "agent")
	srv := startMCP(t, curator)
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	list, err := srv.cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var task strings.Builder
	for _, tool := range list.Tools {
		task.WriteString("please call " + tool.Name + " {}\n")
	}
	errOut, code, rec := curator.agentTask(t, "--task", task.String())
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	perms := kinds(contracttest.ReadACPRecords(t, rec), "permission")
	if len(perms) != len(list.Tools) {
		t.Fatalf("%d permission requests for %d tools", len(perms), len(list.Tools))
	}
	for _, p := range perms {
		if p["outcome"] != "selected:allow" {
			t.Errorf("%s: %v", p["title"], p["outcome"])
		}
	}
}
