package contract

// Contract tests of the sections of a decision (title, context, consequences, supersedes)
// through the CLI and the MCP tools, against the real hub.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCLIDecisionSections: decision record and change take --title, --context, --consequences and
// --supersedes, and --context-file and --consequences-file for long texts. decision list shows
// them, and the decisions that replace one another, and --json holds the derived supersededBy.
func TestCLIDecisionSections(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	s1 := newSession()
	ada.join(s1)

	ada.ok("decision", "record", "We ship on Mondays.")
	long := filepath.Join(t.TempDir(), "context.md")
	if err := os.WriteFile(long, []byte("Mondays collided with the audit.\n\n- a\n- b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	v := ada.ok("decision", "record", "--title", "Release day", "--context-file", long, "--consequences", "Hotfixes wait.", "--supersedes", "1", "We ship on Friday.")
	d, _ := v["decision"].(map[string]any)
	if d["id"] != float64(2) || d["title"] != "Release day" || d["context"] != "Mondays collided with the audit.\n\n- a\n- b\n" ||
		d["consequences"] != "Hotfixes wait." || fmt.Sprint(d["supersedes"]) != "[1]" {
		t.Fatalf("decision record: %v", v)
	}
	out, _, code := ada.run("decision", "list")
	want := "#1 ada: We ship on Mondays. [replaced by #2]\n#2 ada: Release day: We ship on Friday. [replaces #1]\n"
	if code != 0 || out != want {
		t.Fatalf("decision list: exit %d, %q, want %q", code, out, want)
	}
	first := listOf(t, ada.ok("decision", "list"), "decisions")[0]
	if fmt.Sprint(first["supersededBy"]) != "[2]" {
		t.Fatalf("decision list --json: %v", first)
	}

	// Several IDs: repeat the flag or separate them by commas. A change replaces all parts.
	v = ada.ok("decision", "record", "--session", s1, "--supersedes", "1,2", "--title", "Both", "Three.")
	if d, _ := v["decision"].(map[string]any); fmt.Sprint(d["supersedes"]) != "[1 2]" || d["staged"] != true {
		t.Fatalf("decision record --supersedes 1,2: %v", v)
	}
	if out, _, code := ada.run("decision", "change", "3", "--session", s1, "--context", "Why.", "Three, changed."); code != 0 || out != "decision 3 changed\n" {
		t.Fatalf("decision change: exit %d, %q", code, out)
	}
	last := listOf(t, ada.ok("decision", "list", "--after", "2"), "decisions")[0]
	if last["text"] != "Three, changed." || last["context"] != "Why." || last["title"] != nil || last["supersedes"] != nil {
		t.Fatalf("decision after the change: %v", last)
	}

	ada.fails(1, "invalid_argument", "decision", "record", "--supersedes", "99", "No such decision.")
	ada.fails(1, "invalid_argument", "decision", "record", "--title", strings.Repeat("x", 121), "Too long.")
	ada.fails(2, "usage", "decision", "record", "--supersedes", "x", "Not an ID.")
	ada.fails(2, "usage", "decision", "record", "--context", "a", "--context-file", long, "Both.")
}

// TestMCPDecisionSections: decision_record and decision_change take title, context, consequences
// and supersedes, and decision_list returns them with the derived supersededBy.
func TestMCPDecisionSections(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	s := startMCP(t, bot)
	s1 := newSession()
	bot.join(s1)

	s.ok("decision_record", map[string]any{"text": "We ship on Mondays."})
	v := s.ok("decision_record", map[string]any{"text": "We ship on Friday.", "title": "Release day", "context": "Mondays collided.",
		"consequences": "Hotfixes wait.", "supersedes": []any{1}})
	if d, _ := v["decision"].(map[string]any); d["title"] != "Release day" || d["context"] != "Mondays collided." ||
		d["consequences"] != "Hotfixes wait." || fmt.Sprint(d["supersedes"]) != "[1]" {
		t.Fatalf("decision_record: %v", v)
	}
	list := listOf(t, s.ok("decision_list", nil), "decisions")
	if first := list[0]; fmt.Sprint(first["supersededBy"]) != "[2]" {
		t.Fatalf("decision_list: %v", list)
	}
	s.fails("invalid_argument", "decision_record", map[string]any{"text": "x", "supersedes": []any{7}})
	st := s.ok("decision_record", map[string]any{"text": "Staged.", "session": s1, "title": "T"})
	id := st["decision"].(map[string]any)["id"]
	ch := s.ok("decision_change", map[string]any{"id": id, "session": s1, "text": "Staged, changed.", "context": "C."})
	if d, _ := ch["decision"].(map[string]any); d["title"] != nil || d["context"] != "C." || d["text"] != "Staged, changed." {
		t.Fatalf("decision_change: %v", ch)
	}
}
