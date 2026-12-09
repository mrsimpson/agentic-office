package contract

// Contract tests of the CLI for team agents (dec-team-agents): "office team-agent" and "office
// agent run --team-agent" with the ACP test double as the harness. The hub is real. The tests check
// what the CLI does and shows, never how long it takes.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	archivev1 "github.com/mrsimpson/agentic-office/hub/archive/api"
	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	tenantv1 "github.com/mrsimpson/agentic-office/hub/tenant/api"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// actorOf returns the actor for the key of a CLI user, so that a test can push with Git.
func (u *officeUser) actorOf(t *testing.T) *contracttest.Actor {
	t.Helper()
	key, err := auth.ReadKey(u.key)
	if err != nil {
		t.Fatal(err)
	}
	return u.m.srv.WithKey(t, key)
}

// definitionVersion returns the version of the definition of agent in the archive.
func definitionVersion(t *testing.T, a *contracttest.Actor, agent string) string {
	t.Helper()
	res, err := a.Archive.ReadFile(testCtx(t), &archivev1.ReadFileRequest{Path: "agents/" + agent + ".protected.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetFile().GetVersion()
}

// A tenant admin creates and removes team agents with the CLI, and every member lists them.
func TestTeamAgentCLI(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bob := m.user("ada", "Ada", "human"), m.user("bob", "Bob", "human")

	bob.fails(1, "permission_denied", "team-agent", "create", "minutes")
	created := ada.ok("team-agent", "create", "minutes", "--name", "Minutes keeper")
	if created["agentId"] != "minutes" || created["tenantId"] != contracttest.DefaultTenant {
		t.Fatalf("create: %v", created)
	}
	out, errOut, code := bob.run("team-agent", "list")
	if code != 0 || !strings.Contains(out, "minutes\tMinutes keeper") {
		t.Fatalf("list: %d %q %q", code, out, errOut)
	}
	bob.fails(1, "permission_denied", "team-agent", "remove", "minutes")
	ada.ok("team-agent", "remove", "minutes")
	out, _, _ = bob.run("team-agent", "list")
	if !strings.Contains(out, "(removed)") {
		t.Fatalf("list after the removal: %q", out)
	}
	ada.fails(1, "already_exists", "team-agent", "create", "bob")
}

// A tenant admin assigns the shipped templates with the CLI. The note taker and the archivist are
// there for every tenant, and the definition lands in the repository of the tenant.
func TestTeamAgentTemplateCLI(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bob := m.user("ada", "Ada", "human"), m.user("bob", "Bob", "human")

	out, errOut, code := bob.run("team-agent", "templates")
	if code != 0 || !strings.Contains(out, "note-taker\t") || !strings.Contains(out, "archivist\t") {
		t.Fatalf("templates: %d %q %q", code, out, errOut)
	}
	bob.fails(1, "permission_denied", "team-agent", "create", "notes", "--template", "note-taker")
	ada.fails(1, "invalid_argument", "team-agent", "create", "notes", "--template", "nothing")
	created := ada.ok("team-agent", "create", "notes", "--template", "note-taker")
	if created["agentId"] != "notes" || created["template"] != "note-taker" || created["definitionVersion"] == "" {
		t.Fatalf("create with a template: %v", created)
	}
	if v := definitionVersion(t, bob.actorOf(t), "notes"); v != created["definitionVersion"] {
		t.Fatalf("the written version is %v, the file is at %v", created["definitionVersion"], v)
	}
	out, _, _ = bob.run("team-agent", "list")
	if !strings.Contains(out, "notes\tNote taker") {
		t.Fatalf("list: %q", out)
	}
}

// A member starts a team agent. The agent runs with the role of its definition, writes as the team
// agent, and its harness gets a token and never the key of the agent launcher. Another member who
// starts the same agent in the same session is told "already joined".
func TestTeamAgentRun(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bob := m.user("ada", "Ada", "human"), m.user("bob", "Bob", "human")
	ada.ok("team-agent", "create", "minutes", "--name", "Minutes keeper")
	adaActor := ada.actorOf(t)
	p := newPusher(t, m.srv, adaActor, "Ada", contracttest.DefaultTenant)
	p.commitFile("agents/minutes.protected.yaml", "schema: office.agent.v1\nrole: |\n  You keep the minutes. please say \"Minutes keeper here.\"\nallow: [fetch]\nwake:\n  strategy: turn-end\n")
	p.mustPush()
	version := definitionVersion(t, adaActor, "minutes")

	sid := newSession()
	adaLog := ada.join(sid).LogPath

	// The definition is not confirmed yet, and nobody answers the question.
	_, errOut, code := bob.run("agent", "run", "--session", sid, "--team-agent", "minutes", "--", contracttest.ACPDouble(t))
	if code == 0 || !strings.Contains(errOut, version) || !strings.Contains(errOut, "You keep the minutes.") || !strings.Contains(errOut, "fetch") {
		t.Fatalf("a definition that is not confirmed: exit %d\n%s", code, errOut)
	}
	_, errOut, code = bob.run("agent", "run", "--session", sid, "--team-agent", "minutes", "--confirm", "not-this-version", "--", contracttest.ACPDouble(t))
	if code == 0 || !strings.Contains(errOut, "not-this-version") {
		t.Fatalf("a wrong version: exit %d\n%s", code, errOut)
	}
	_, errOut, code = bob.run("agent", "run", "--session", sid, "--team-agent", "minutes", "--role", "x", "--", contracttest.ACPDouble(t))
	if code == 0 || !strings.Contains(errOut, "role") {
		t.Fatalf("a role with a team agent: exit %d\n%s", code, errOut)
	}

	run, rec := bob.agentRun(t, sid, "--team-agent", "minutes", "--confirm", version)
	lines := waitUtterance(t, adaLog, "minutes", "Minutes keeper here.")
	var join *json.RawMessage
	for _, l := range lines {
		if j := l.ev.GetParticipantJoined(); j != nil && j.GetParticipantId() == "minutes" {
			if j.GetAgentLauncher() != "bob" || j.GetDefinitionVersion() != version {
				t.Errorf("the join of the team agent: %v", j)
			}
			join = new(json.RawMessage)
		}
	}
	if join == nil {
		t.Fatal("the team agent did not join the session")
	}

	// The harness gets the MCP server with a token file and no key.
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool { return r.Kind() == "session/new" })
	env := map[string]string{}
	for _, r := range recs {
		if r.Kind() != "session/new" {
			continue
		}
		for _, e := range r["params"].(map[string]any)["mcpServers"].([]any)[0].(map[string]any)["env"].([]any) {
			kv := e.(map[string]any)
			env[kv["name"].(string)] = kv["value"].(string)
		}
	}
	if env["OFFICE_KEY"] != "" || env["OFFICE_TOKEN_FILE"] == "" {
		t.Fatalf("the harness must get a token file and no key: %v", env)
	}
	if b, err := os.ReadFile(env["OFFICE_TOKEN_FILE"]); err != nil || !strings.Contains(string(b), `"participant_id":"minutes"`) || strings.Contains(string(b), bob.key) {
		t.Errorf("the token file: %s, %v", b, err)
	}

	// Ada starts the same agent in the same session: refused.
	// Ada works on another computer: her own runtime directory, so that she shares no join state.
	second, _ := ada.agentRunIn(t, t.TempDir(), []string{"OFFICE_RUNTIME_DIR=" + t.TempDir()},
		"--session", sid, "--team-agent", "minutes", "--confirm", version, "--", contracttest.ACPDouble(t))
	select {
	case <-second.Done():
	case <-time.After(patience):
		t.Fatal("the second runner did not stop")
	}
	if !strings.Contains(second.Stderr(), "already joined") {
		t.Errorf("the second runner: %s", second.Stderr())
	}
	// The first one goes on.
	select {
	case <-run.Done():
		t.Fatalf("the first runner stopped: %s", run.Stderr())
	default:
	}
}

// A definition that changed since it was confirmed is shown again, with the added tools first.
func TestTeamAgentDefinitionChanged(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	ada.ok("team-agent", "create", "minutes")
	adaActor := ada.actorOf(t)
	p := newPusher(t, m.srv, adaActor, "Ada", contracttest.DefaultTenant)
	p.commitFile("agents/minutes.protected.yaml", "schema: office.agent.v1\nrole: You keep the minutes.\n")
	p.mustPush()
	v1 := definitionVersion(t, adaActor, "minutes")
	sid := newSession()
	ada.join(sid)

	// Confirm the first version and let the runner start once.
	first, _ := ada.agentRun(t, sid, "--team-agent", "minutes", "--confirm", v1)
	waitUntil(t, patience, "the first run has started", func() bool { return strings.Contains(first.Stderr(), "joined") })
	first.Kill()

	p.commitFile("agents/minutes.protected.yaml", "schema: office.agent.v1\nrole: You keep the minutes.\nallow: [fetch, shell]\n")
	p.mustPush()
	v2 := definitionVersion(t, adaActor, "minutes")
	_, errOut, code := ada.run("agent", "run", "--session", sid, "--team-agent", "minutes", "--", contracttest.ACPDouble(t))
	if code == 0 || !strings.Contains(errOut, v2) || !strings.Contains(errOut, "adds tools") || !strings.Contains(errOut, "fetch, shell") {
		t.Fatalf("a changed definition: exit %d\n%s", code, errOut)
	}
}

// A runner of a team agent stops when a tenant admin removes the agent: its token ends at once, and
// the runner cannot get a new one. The hub gives short tokens and the runner checks its token
// often, so that the test does not wait for the usual intervals. The token of the pusher is a fixed
// text, so it is fetched right before the push and the lifetime leaves room for a slow machine.
func TestTeamAgentRemovedStopsRunner(t *testing.T) {
	t.Parallel()
	m := newMachineWith(t, "-token-ttl", "10s")
	ada, bob := m.user("ada", "Ada", "human"), m.user("bob", "Bob", "human")
	ada.ok("team-agent", "create", "minutes")
	adaActor := ada.actorOf(t)
	p := newPusher(t, m.srv, adaActor, "Ada", contracttest.DefaultTenant)
	p.commitFile("agents/minutes.protected.yaml", "schema: office.agent.v1\nrole: You keep the minutes. please say \"Minutes keeper here.\"\n")
	p.token = tokenOf(t, adaActor)
	p.mustPush()
	version := definitionVersion(t, adaActor, "minutes")
	sid := newSession()
	adaLog := ada.join(sid).LogPath

	// The project file asks for a slow check; the flag wins over it.
	run, _ := bob.agentRunIn(t, startDir(t, "agent:\n  token-check: 1h\n", nil), nil, "--session", sid,
		"--team-agent", "minutes", "--confirm", version, "--token-check", "1s", "--", contracttest.ACPDouble(t))
	waitUtterance(t, adaLog, "minutes", "Minutes keeper here.")
	ada.ok("team-agent", "remove", "minutes")
	// Someone speaks, so that the runner has a reason to call the hub.
	if _, err := ada.actorOf(t).Commands.SubmitUtterance(testCtx(t), &sessioncommandsv1.SubmitUtteranceRequest{SessionId: sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: "ada", Text: "Are you still there?", Modality: sessionstreamv1.Modality_MODALITY_TEXT}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-run.Done():
	case <-time.After(patience):
		t.Fatalf("the runner of a removed team agent did not stop:\n%s", run.Stderr())
	}
}

// A team agent runs without a human, with a key that a tenant admin registered for it: the runner
// joins as the agent with that key, as for a personal agent, and takes its role from the same
// definition. Its join names no agent launcher, and the harness gets the key, not a token file.
func TestTeamAgentRunWithOwnKey(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	ada.ok("team-agent", "create", "minutes")
	keyFile := filepath.Join(t.TempDir(), "minutes.pem")
	agent := m.userWithKey(keyFile)
	created := agent.ok("key", "create")
	ada.ok("admin", "key", "add", "minutes", created["publicKey"].(string))

	adaActor := ada.actorOf(t)
	p := newPusher(t, m.srv, adaActor, "Ada", contracttest.DefaultTenant)
	p.commitFile("agents/minutes.protected.yaml", "schema: office.agent.v1\nrole: |\n  please say \"Minutes keeper on a server.\"\n")
	p.mustPush()
	version := definitionVersion(t, adaActor, "minutes")
	sid := newSession()
	adaLog := ada.join(sid).LogPath

	// The definition has to be confirmed, also on a server.
	_, errOut, code := agent.run("agent", "run", "--session", sid, "--team-agent", "minutes", "--", contracttest.ACPDouble(t))
	if code == 0 || !strings.Contains(errOut, version) {
		t.Fatalf("a definition that is not confirmed: exit %d\n%s", code, errOut)
	}

	_, rec := agent.agentRun(t, sid, "--team-agent", "minutes", "--confirm", version)
	lines := waitUtterance(t, adaLog, "minutes", "Minutes keeper on a server.")
	// A server starts only with the version that its operator names, also after it started once.
	_, errOut, code = agent.run("agent", "run", "--session", sid, "--team-agent", "minutes", "--confirm", "an-older-version", "--", contracttest.ACPDouble(t))
	if code == 0 || !strings.Contains(errOut, "an-older-version") {
		t.Fatalf("a version that is not the current one: exit %d\n%s", code, errOut)
	}
	for _, l := range lines {
		if j := l.ev.GetParticipantJoined(); j != nil && j.GetParticipantId() == "minutes" && (j.GetAgentLauncher() != "" || j.GetDefinitionVersion() != "") {
			t.Errorf("the join of a team agent with its own key names a launcher: %v", j)
		}
	}
	_, recs := contracttest.WaitACPRecord(t, rec, patience, func(r contracttest.ACPRecord) bool { return r.Kind() == "session/new" })
	for _, r := range recs {
		if r.Kind() != "session/new" {
			continue
		}
		env := map[string]string{}
		for _, e := range r["params"].(map[string]any)["mcpServers"].([]any)[0].(map[string]any)["env"].([]any) {
			kv := e.(map[string]any)
			env[kv["name"].(string)] = kv["value"].(string)
		}
		if env["OFFICE_KEY"] != keyFile || env["OFFICE_TOKEN_FILE"] != "" {
			t.Errorf("the harness of a team agent with a key gets its key, and no token file: %v", env)
		}
	}
}

// A tenant admin renews a team agent with "office team-agent update": the definition of a template
// again, the display name, or both. The new definition makes every agent launcher confirm again.
func TestTeamAgentUpdateCLI(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bob := m.user("ada", "Ada", "human"), m.user("bob", "Bob", "human")
	ada.ok("team-agent", "create", "curator", "--template", "curator")
	adaActor := ada.actorOf(t)
	template := func(name string) string {
		res, err := adaActor.Tenant.ListAgentTemplates(testCtx(t), &tenantv1.ListAgentTemplatesRequest{})
		if err != nil {
			t.Fatal(err)
		}
		for _, tpl := range res.GetTemplates() {
			if tpl.GetName() == name {
				return tpl.GetDefinition()
			}
		}
		t.Fatalf("no template %s", name)
		return ""
	}
	content := func() string {
		res, err := adaActor.Archive.ReadFile(testCtx(t), &archivev1.ReadFileRequest{Path: "agents/curator.protected.yaml"})
		if err != nil {
			t.Fatal(err)
		}
		return string(res.GetFile().GetContent())
	}

	// The refusals.
	bob.fails(1, "permission_denied", "team-agent", "update", "curator", "--template", "curator")
	ada.fails(1, "not_found", "team-agent", "update", "nobody", "--name", "Nobody")
	ada.fails(1, "invalid_argument", "team-agent", "update", "curator", "--template", "nothing")
	if _, errOut, code := ada.run("team-agent", "update", "curator"); code != 2 || !strings.Contains(errOut, "at least one flag") {
		t.Fatalf("no flag: exit %d, %q", code, errOut)
	}

	// The tenant changed the definition and an agent launcher confirmed it. The update writes the
	// template again, so the agent launcher is asked again.
	p := newPusher(t, m.srv, adaActor, "Ada", contracttest.DefaultTenant)
	p.commitFile("agents/curator.protected.yaml", "schema: office.agent.v1\nrole: An old curator.\n")
	p.mustPush()
	v1 := definitionVersion(t, adaActor, "curator")
	sid := newSession()
	ada.join(sid)
	first, _ := ada.agentRun(t, sid, "--team-agent", "curator", "--confirm", v1)
	waitUntil(t, patience, "the first run has started", func() bool { return strings.Contains(first.Stderr(), "joined") })
	first.Kill()

	updated := ada.ok("team-agent", "update", "curator", "--template", "curator")
	v2, _ := updated["definitionVersion"].(string)
	if updated["template"] != "curator" || v2 == "" || v2 == v1 || v2 != definitionVersion(t, adaActor, "curator") || content() != template("curator") {
		t.Fatalf("update with a template: %v, file at %s", updated, definitionVersion(t, adaActor, "curator"))
	}
	_, errOut, code := ada.run("agent", "run", "--session", sid, "--team-agent", "curator", "--", contracttest.ACPDouble(t))
	if code == 0 || !strings.Contains(errOut, v2) || !strings.Contains(errOut, "changed since the version that you confirmed") {
		t.Fatalf("the agent launcher is not asked again: exit %d\n%s", code, errOut)
	}

	// The same text again writes nothing.
	before := mainOf(t, m.srv, contracttest.DefaultTenant)
	again := ada.ok("team-agent", "update", "curator", "--template", "curator")
	if again["definitionVersion"] != v2 || mainOf(t, m.srv, contracttest.DefaultTenant) != before {
		t.Fatalf("an update with the same text: %v", again)
	}

	// The name alone leaves the definition, and both together change both.
	named := ada.ok("team-agent", "update", "curator", "--name", "Wiki curator")
	if named["displayName"] != "Wiki curator" || named["definitionVersion"] != nil || mainOf(t, m.srv, contracttest.DefaultTenant) != before {
		t.Fatalf("update with a name: %v", named)
	}
	if out, _, _ := bob.run("team-agent", "list"); !strings.Contains(out, "curator\tWiki curator") {
		t.Fatalf("list: %q", out)
	}
	p.mustGit("pull", "-q", "--rebase")
	p.commitFile("agents/curator.protected.yaml", "schema: office.agent.v1\nrole: An old curator.\n")
	p.mustPush()
	both := ada.ok("team-agent", "update", "curator", "--name", "Curator", "--template", "note-taker")
	if both["displayName"] != "Curator" || both["definitionVersion"] == "" || content() != template("note-taker") {
		t.Fatalf("update with both: %v", both)
	}
	if out, _, _ := bob.run("team-agent", "list"); !strings.Contains(out, "curator\tCurator") {
		t.Fatalf("list: %q", out)
	}

	// A removed agent is refused.
	ada.ok("team-agent", "remove", "curator")
	ada.fails(1, "failed_precondition", "team-agent", "update", "curator", "--name", "Back")
}
