package contract

// Contract tests of "office session import" (if-cli) and the MCP tool session_import (if-mcp):
// both read the import format (dec-import-format) and create a marked, imported session.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// conversationJSON is a conversation in the import format, as in "office help import-format".
const conversationJSON = `{
  "source": "Slack #design, exported 2026-11-06",
  "title": "Design review",
  "participants": [
    {"id": "ada", "name": "Ada", "kind": "human"},
    {"id": "claude", "name": "Claude", "kind": "agent"}
  ],
  "utterances": [
    {"speaker": "ada", "text": "Shall we import old chats?", "time": "2026-11-06T10:00:00Z"},
    {"speaker": "claude", "text": "Yes, as marked sessions.", "time": "2026-11-06T10:00:30Z"},
    {"speaker": "ada", "text": "Decided.", "modality": "voice"}
  ]
}`

// eventTypes reads the events of a session with "office meeting events" and returns their types.
func eventTypes(t *testing.T, u *officeUser, sid string) ([]string, []map[string]any) {
	t.Helper()
	v := u.ok("meeting", "events", "--session", sid, "--limit", "1000")
	raw, _ := v["events"].([]any)
	var types []string
	var evs []map[string]any
	for _, e := range raw {
		m := e.(map[string]any)
		types = append(types, m["type"].(string))
		evs = append(evs, m)
	}
	return types, evs
}

var importedTypes = []string{events.SessionImported, events.ParticipantJoined, events.ParticipantJoined,
	events.UtteranceFinal, events.UtteranceFinal, events.UtteranceFinal, events.ImportCompleted}

func checkImported(t *testing.T, u *officeUser, sid string) {
	t.Helper()
	types, evs := eventTypes(t, u, sid)
	if strings.Join(types, " ") != strings.Join(importedTypes, " ") {
		t.Fatalf("events of the imported session: %v", types)
	}
	si, _ := evs[0]["sessionImported"].(map[string]any)
	if si["source"] != "Slack #design, exported 2026-11-06" || si["title"] != "Design review" {
		t.Errorf("session.imported: %v", evs[0])
	}
	uf, _ := evs[3]["utteranceFinal"].(map[string]any)
	if uf["participantId"] != "imported:ada" || uf["originalTime"] != "2026-11-06T10:00:00Z" || uf["modality"] != "MODALITY_TEXT" {
		t.Errorf("first utterance: %v", evs[3])
	}
	if uf, _ := evs[5]["utteranceFinal"].(map[string]any); uf["modality"] != "MODALITY_VOICE" {
		t.Errorf("voice utterance: %v", evs[5])
	}
}

// TestCLIImport: office session import reads a file or stdin, prints the new session ID, and
// --json gives the event range and the signed tree head. A file that is not in the format is a
// usage error, and nothing is imported.
func TestCLIImport(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	file := filepath.Join(t.TempDir(), "conversation.json")
	if err := os.WriteFile(file, []byte(conversationJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	v := ada.ok("session", "import", file, "--session", "review-2026-11-06")
	if v["sessionId"] != "review-2026-11-06" || v["firstEventId"] != 1.0 || v["lastEventId"] != 7.0 ||
		v["utterances"] != 3.0 || v["participants"] != 2.0 || v["pages"] != 1.0 {
		t.Fatalf("import: %v", v)
	}
	if h, _ := v["treeHead"].(map[string]any); h["treeSize"] != 7.0 || h["sessionId"] != "review-2026-11-06" {
		t.Errorf("tree head: %v", v["treeHead"])
	}
	checkImported(t, ada, "review-2026-11-06")

	// Text output: the session ID on stdout; a new ID if none is given; stdin with "-".
	out, errOut, code := contracttest.RunStdin(t, "office", ada.env, strings.NewReader(conversationJSON), "session", "import", "-")
	sid := strings.TrimSpace(out)
	if code != 0 || !strings.HasPrefix(sid, "import-") || !strings.Contains(errOut, "imported 3 utterances of 2 participants") {
		t.Fatalf("import from stdin: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	checkImported(t, ada, sid)

	// The same file into the same session again: the session holds it all; nothing is imported.
	v = ada.ok("session", "import", file, "--session", "review-2026-11-06")
	if v["extended"] != true || v["previousUtterances"] != 3.0 || v["utterances"] != 0.0 || v["pages"] != 0.0 {
		t.Fatalf("the same file again: %v", v)
	}
	checkImported(t, ada, "review-2026-11-06")
	// The conversation went on: the longer file extends the session after its last event.
	longer := strings.Replace(conversationJSON, `"modality": "voice"}`, `"modality": "voice"},
    {"speaker": "bob", "text": "Late, but agreed."}`, 1)
	longer = strings.Replace(longer, `{"id": "claude", "name": "Claude", "kind": "agent"}`,
		`{"id": "claude", "name": "Claude", "kind": "agent"}, {"id": "bob", "name": "Bob", "kind": "human"}`, 1)
	longerFile := filepath.Join(t.TempDir(), "longer.json")
	if err := os.WriteFile(longerFile, []byte(longer), 0o600); err != nil {
		t.Fatal(err)
	}
	ada.ok("meeting", "join", "review-2026-11-06") // the session takes live events in between
	_, errOut, code = contracttest.Run(t, "office", ada.env, "session", "import", longerFile, "--session", "review-2026-11-06")
	if code != 0 || !strings.Contains(errOut, "extended session review-2026-11-06 after its 3 imported utterances: added 1 utterances and 1 participants") {
		t.Fatalf("longer file: exit %d, stderr %q", code, errOut)
	}
	types, evs := eventTypes(t, ada, "review-2026-11-06")
	if n := len(types); n != 11 || types[8] != events.ParticipantJoined || types[9] != events.UtteranceFinal || types[10] != events.ImportCompleted {
		t.Fatalf("events after the extension: %v", types)
	}
	if uf, _ := evs[9]["utteranceFinal"].(map[string]any); uf["participantId"] != "imported:bob" || uf["text"] != "Late, but agreed." {
		t.Errorf("added utterance: %v", evs[9])
	}
	// A file that does not start with the utterances of the session is a usage error, and the
	// session keeps its events.
	for name, body := range map[string]string{
		"changed text":  strings.Replace(longer, "Decided.", "Decided!", 1),
		"shorter":       conversationJSON,
		"renamed":       strings.Replace(longer, `"name": "Bob"`, `"name": "Robert"`, 1),
		"earlier added": strings.Replace(longer, `"text": "Shall we import old chats?"`, `"text": "Hi."}, {"speaker": "ada", "text": "Shall we import old chats?"`, 1),
	} {
		f := filepath.Join(t.TempDir(), "changed.json")
		if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if v, code := ada.call("session", "import", f, "--session", "review-2026-11-06"); code != 2 {
			t.Errorf("%s: want a usage error, got exit %d: %v", name, code, v)
		}
	}
	if types, _ := eventTypes(t, ada, "review-2026-11-06"); len(types) != 11 {
		t.Errorf("refused files changed the session: %v", types)
	}
	// A live session is not an imported session.
	ada.ok("meeting", "join", "live-2026-11-06")
	ada.fails(1, "failed_precondition", "session", "import", file, "--session", "live-2026-11-06")
	// Bad input is a usage error.
	for name, body := range map[string]string{
		"not JSON":        "source: x",
		"unknown field":   `{"source": "x", "participants": [], "utterances": [], "speakers": []}`,
		"no source":       `{"participants": [], "utterances": []}`,
		"unknown speaker": `{"source": "x", "participants": [], "utterances": [{"speaker": "nobody", "text": "Hi."}]}`,
		"bad kind":        `{"source": "x", "participants": [{"id": "a", "name": "A", "kind": "robot"}], "utterances": []}`,
		"bad time":        `{"source": "x", "participants": [{"id": "a", "name": "A", "kind": "human"}], "utterances": [{"speaker": "a", "text": "Hi.", "time": "yesterday"}]}`,
	} {
		f := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		v, code := ada.call("session", "import", f, "--session", "bad")
		if e, _ := v["error"].(map[string]any); code != 2 || e["code"] != "usage" {
			t.Errorf("%s: want a usage error, got exit %d: %v", name, code, v)
		}
	}
	if types, _ := eventTypes(t, ada, "bad"); len(types) != 0 {
		t.Errorf("bad input was imported: %v", types)
	}
	ada.fails(2, "usage", "session", "import")
}

// TestMCPImport: session_import takes the conversation as an object or as a file and returns the
// same result as the CLI.
func TestMCPImport(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	s := startMCP(t, bot)
	var conv map[string]any
	if err := json.Unmarshal([]byte(conversationJSON), &conv); err != nil {
		t.Fatal(err)
	}
	v := s.ok("session_import", map[string]any{"conversation": conv, "session": "mcp-import"})
	if v["sessionId"] != "mcp-import" || v["lastEventId"] != 7.0 || v["utterances"] != 3.0 {
		t.Fatalf("session_import: %v", v)
	}
	checkImported(t, bot, "mcp-import")

	file := filepath.Join(t.TempDir(), "conversation.json")
	if err := os.WriteFile(file, []byte(conversationJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	v = s.ok("session_import", map[string]any{"file": file})
	sid, _ := v["sessionId"].(string)
	if !strings.HasPrefix(sid, "import-") {
		t.Fatalf("session_import from a file: %v", v)
	}
	checkImported(t, bot, sid)

	s.fails("usage", "session_import", map[string]any{})
	s.fails("usage", "session_import", map[string]any{"file": file, "conversation": conv})
	s.fails("usage", "session_import", map[string]any{"conversation": map[string]any{"source": "", "participants": []any{}, "utterances": []any{}}})
	// The same conversation into the same session: the session holds it all, nothing is added.
	if v := s.ok("session_import", map[string]any{"conversation": conv, "session": "mcp-import"}); v["extended"] != true || v["utterances"] != 0.0 {
		t.Errorf("the same conversation again: %v", v)
	}
	checkImported(t, bot, "mcp-import")
}

// TestCLISessionList: office session list shows the sessions that the participant may see, with
// the mark of an import, and --json gives the list.
func TestCLISessionList(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	if v := ada.ok("session", "list"); fmt.Sprint(v["sessions"]) != "[]" {
		t.Fatalf("empty list: %v", v)
	}
	file := filepath.Join(t.TempDir(), "conversation.json")
	if err := os.WriteFile(file, []byte(conversationJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	ada.ok("session", "import", file, "--session", "review-old")
	v := ada.ok("session", "list")
	ss, _ := v["sessions"].([]any)
	if len(ss) != 1 {
		t.Fatalf("list: %v", v)
	}
	s := ss[0].(map[string]any)
	if s["sessionId"] != "review-old" || s["title"] != "Design review" || s["imported"] != true || s["startedAt"] == nil {
		t.Errorf("session in the list: %v", s)
	}
	if out, _, code := ada.run("session", "list"); code != 0 || !strings.HasPrefix(out, "review-old (imported, original 2026-11-06T10:00:00Z to 2026-11-06T10:00:30Z) \"Design review\"\t") {
		t.Errorf("text: exit %d, %q", code, out)
	}
	ada.fails(2, "usage", "session", "list", "extra")
}
