//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/logfile"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// TestTwoCLIParticipants: a human and an agent on one machine join a session with the office
// CLI. The agent reacts to what it reads in its local log, only with CLI commands. Both local
// logs end with session.ended and are equal.
func TestTwoCLIParticipants(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	runtime := filepath.Join(t.TempDir(), "run")
	envFor := func(key string) []string {
		return []string{"OFFICE_HUB=" + srv.URL, "OFFICE_CA_CERT=" + srv.CertFile, "OFFICE_TENANT=" + contracttest.DefaultTenant, "OFFICE_KEY=" + key,
			"OFFICE_RUNTIME_DIR=" + runtime, "OFFICE_SESSION=", "OFFICE_JSON="}
	}
	office := func(env []string, args ...string) map[string]any {
		t.Helper()
		out, errOut, code := contracttest.Run(t, "office", env, append(args, "--json")...)
		var v map[string]any
		if code != 0 || json.Unmarshal([]byte(out), &v) != nil {
			t.Fatalf("office %v: exit %d, %q, %q", args, code, out, errOut)
		}
		return v
	}
	adminKey := filepath.Join(t.TempDir(), "admin.pem")
	if err := auth.WriteKey(adminKey, srv.AdminKey); err != nil {
		t.Fatal(err)
	}
	admin := envFor(adminKey)
	user := func(pid, name, kind string) []string {
		env := envFor(filepath.Join(t.TempDir(), pid+".pem"))
		k := office(env, "key", "create")
		office(admin, "admin", "user", "create", pid, k["publicKey"].(string), "--name", name, "--kind", kind)
		srv.EnsureMember(t, pid)
		return env
	}
	ada, bot := user("ada", "Ada", "human"), user("bot", "Bot", "agent")

	const sid = "weekly"
	join := func(env []string) (string, int) {
		v := office(env, "meeting", "join", sid)
		pid := int(v["replicatorPid"].(float64))
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
		return v["logPath"].(string), pid
	}
	adaLog, adaRep := join(ada)
	botLog, botRep := join(bot)

	read := func(path string) []*sessionstreamv1.Event {
		b, _ := os.ReadFile(path)
		var out []*sessionstreamv1.Event
		for _, l := range strings.SplitAfter(string(b), "\n") {
			if ev, err := logfile.UnmarshalLine([]byte(l)); strings.HasSuffix(l, "\n") && err == nil {
				out = append(out, ev)
			}
		}
		return out
	}
	waitFor := func(path, what string, match func(*sessionstreamv1.Event) bool) *sessionstreamv1.Event {
		t.Helper()
		deadline := time.Now().Add(patience)
		for time.Now().Before(deadline) {
			for _, ev := range read(path) {
				if match(ev) {
					return ev
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for %s in %s", what, path)
		return nil
	}

	office(ada, "say", "Bot, can you show the budget?")
	office(ada, "signal", "turn-end")
	// The agent follows its log and wakes up on turn.end.
	turn := waitFor(botLog, "turn.end", func(ev *sessionstreamv1.Event) bool { return ev.GetType() == events.TurnEnd })
	if turn.GetTurnEnd().GetParticipantId() != "ada" {
		t.Fatalf("turn.end of %q", turn.GetTurnEnd().GetParticipantId())
	}
	// The agent creates slides in the Slidev format and shows them (rs-agent-shows-artifact).
	deck := filepath.Join(t.TempDir(), "budget.md")
	if err := os.WriteFile(deck, []byte("# Costs\n\n- Rent: 4,000 EUR\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	deckID := office(bot, "slides", "create", "slides/budget.md", deck)["path"].(string)
	office(bot, "hand", "raise", "--topic", "budget")
	office(bot, "stage", "focus", deckID)
	office(bot, "minutes", "update", "Ada asked for the budget. Bot showed slides/budget.md.")
	waitFor(adaLog, "hand.raised of bot", func(ev *sessionstreamv1.Event) bool {
		return ev.GetType() == events.HandRaised && ev.GetHandRaised().GetParticipantId() == "bot"
	})
	// Ada reads the shown path from her log and reads the deck.
	shown := waitFor(adaLog, "artifact.focused", func(ev *sessionstreamv1.Event) bool { return ev.GetType() == events.ArtifactFocused })
	if shown.GetArtifactFocused().GetArtifactId() != "slides/budget.md" {
		t.Fatalf("shown artifact %q, want slides/budget.md", shown.GetArtifactFocused().GetArtifactId())
	}
	got := office(ada, "document", "get", shown.GetArtifactFocused().GetArtifactId())
	if c, _ := got["content"].(string); !strings.Contains(c, "schema: office.slides.v1") || !strings.Contains(c, "- Rent: 4,000 EUR") {
		t.Fatalf("document get of the deck: %v", got)
	}
	// The hub keeps only the Markdown file of the deck in its archive.
	if y := contracttest.Git(t, srv.ArchiveDir(), "show", "HEAD:slides/budget.md"); !strings.Contains(y, "Rent: 4,000 EUR") {
		t.Fatalf("the deck in the archive:\n%s", y)
	}
	if all := contracttest.Git(t, srv.ArchiveDir(), "ls-tree", "-r", "--name-only", "HEAD"); strings.Contains(all, ".html") {
		t.Fatalf("the archive holds a rendered deck:\n%s", all)
	}
	// The stage of the session, opened with the link from the CLI, shows the slides, the raised
	// hand and the minutes, and then the end of the session.
	stage := openStage(t, srv, office(ada, "stage", "link", "--read-only")["url"].(string))
	stage.waitFor(t, "slides, hand and the minutes as a tab on the stage", `class="deck"`, `data-artifact="slides/budget.md"`,
		`data-participant="bot"`, `data-artifact="minutes"`)
	// The minutes are an artifact: focusing them shows their text.
	office(bot, "stage", "focus", "minutes")
	stage.waitFor(t, "the minutes on the stage", `Ada asked for the budget.`)
	office(ada, "meeting", "end")
	stage.waitFor(t, "the end on the stage", `data-status="ended"`, "event: end")

	for _, pid := range []int{adaRep, botRep} {
		deadline := time.Now().Add(patience)
		for syscall.Kill(pid, 0) == nil && !zombie(pid) {
			if time.Now().After(deadline) {
				t.Fatalf("replicator %d did not stop after session.ended", pid)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	a, b := read(adaLog), read(botLog)
	if len(a) == 0 || len(a) != len(b) || a[len(a)-1].GetType() != events.SessionEnded {
		t.Fatalf("logs: ada %d lines, bot %d lines", len(a), len(b))
	}
	ab, _ := os.ReadFile(adaLog)
	bb, _ := os.ReadFile(botLog)
	if string(ab) != string(bb) {
		t.Fatal("the two local logs differ")
	}

	// The minutes are stored (rs-session-ends), and the agent records a decision of the session.
	mins, _ := office(ada, "minutes", "show", sid)["minutes"].(map[string]any)
	if mins["text"] != "Ada asked for the budget. Bot showed slides/budget.md." || mins["sessionId"] != sid ||
		mins["authorParticipantId"] != "bot" || mins["authorKind"] != "AUTHOR_KIND_AGENT" {
		t.Fatalf("minutes of the session: %v", mins)
	}
	office(bot, "decision", "record", "--session", sid, "Budget agreed.")
	list := office(ada, "decision", "list", "--session", sid)
	ds, _ := list["decisions"].([]any)
	if len(ds) != 1 {
		t.Fatalf("decisions of the session: %v", list)
	}
	if d, _ := ds[0].(map[string]any); d["text"] != "Budget agreed." || d["authorParticipantId"] != "bot" {
		t.Fatalf("decisions of the session: %v", list)
	}
}

func zombie(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	return i > 0 && i+2 < len(s) && s[i+2] == 'Z'
}
