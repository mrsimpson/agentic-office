package contract

// The guard of the schemas (dec-session-schema): a change of a stored form must come with a new
// schema, and stored data of every older schema must stay usable.
//
// The files lie in testdata/schema/<schema>/:
//
//   - contract.txt is the recorded form of the contract of a schema: every message, field and
//     enum value that decides how stored data looks, and the dotted type of every event.
//   - log.jsonl and tree-head.yaml are a stored session of that schema, as a hub of that schema
//     wrote it to the archive (only for session schemas).
//
// What to do when a test of this file fails is in tests/README.md ("Schema guard").

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	"github.com/mrsimpson/agentic-office/hub/records/check"
	decisionv1 "github.com/mrsimpson/agentic-office/hub/records/decision/api"
	ingestv1 "github.com/mrsimpson/agentic-office/hub/records/ingest/api"
	minutesv1 "github.com/mrsimpson/agentic-office/hub/records/minutes/api"
	notev1 "github.com/mrsimpson/agentic-office/hub/records/note/api"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/logfile"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/merkle"
)

// updateSchemaEnv makes the tests of this file write the files of the current schemas instead of
// comparing them. Use it only together with a new schema.
const updateSchemaEnv = "OFFICE_UPDATE_SCHEMA"

// firstSessionRevision is the oldest revision of the session schema that a store may still hold.
// Raise it only when the maintainer says that no store needs the older ones (AGENTS.md).
const firstSessionRevision = 1

const schemaDir = "testdata/schema"

// oldLineDir holds a stored session of oldLineSchema with an artifact.shown event in its old
// line form.
const (
	oldLineSchema = "office.sessionstream.v1/1"
	oldLineDir    = schemaDir + "/office.sessionstream.v1/1-artifact-shown"
)

// contractText returns the stored form of the root messages, and of every message and enum they
// use, in a stable text. Comments and the order of the declarations do not count.
func contractText(roots ...protoreflect.MessageDescriptor) string {
	var lines []string
	seen := map[protoreflect.FullName]bool{}
	var message func(protoreflect.MessageDescriptor)
	enum := func(e protoreflect.EnumDescriptor) {
		if seen[e.FullName()] {
			return
		}
		seen[e.FullName()] = true
		for j := 0; j < e.Values().Len(); j++ {
			lines = append(lines, fmt.Sprintf("enum %s %06d %s", e.FullName(), e.Values().Get(j).Number(), e.Values().Get(j).Name()))
		}
	}
	message = func(m protoreflect.MessageDescriptor) {
		if seen[m.FullName()] {
			return
		}
		seen[m.FullName()] = true
		lines = append(lines, fmt.Sprintf("message %s", m.FullName()))
		for j := 0; j < m.Fields().Len(); j++ {
			f := m.Fields().Get(j)
			typ := f.Kind().String()
			if f.Message() != nil {
				typ = string(f.Message().FullName())
				message(f.Message())
			} else if f.Enum() != nil {
				typ = string(f.Enum().FullName())
				enum(f.Enum())
			}
			if f.IsList() {
				typ = "list of " + typ
			}
			group := ""
			if o := f.ContainingOneof(); o != nil && !o.IsSynthetic() {
				group = " oneof=" + string(o.Name())
			} else if f.HasOptionalKeyword() {
				group = " optional"
			}
			lines = append(lines, fmt.Sprintf("field %s %06d %s json=%s type=%s%s", m.FullName(), f.Number(), f.Name(), f.JSONName(), typ, group))
		}
	}
	for _, r := range roots {
		message(r)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n") + "\n"
}

// eventTypesText returns the dotted type of every event payload. The type is part of the leaf of
// an event and of its stored line.
func eventTypesText() string {
	var lines []string
	fields := (&sessionstreamv1.Event{}).ProtoReflect().Descriptor().Oneofs().ByName("payload").Fields()
	for i := 0; i < fields.Len(); i++ {
		ev := &sessionstreamv1.Event{}
		ev.ProtoReflect().Set(fields.Get(i), protoreflect.ValueOfMessage(ev.ProtoReflect().NewField(fields.Get(i)).Message()))
		lines = append(lines, fmt.Sprintf("type %s %q", fields.Get(i).Name(), events.TypeOf(ev)))
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n") + "\n"
}

// checkRecorded compares the contract of a schema with its recorded form. With additive set, the
// recorded form may grow by fields: see onlyNewFields.
func checkRecorded(t *testing.T, schema, got string, additive bool) {
	t.Helper()
	file := filepath.Join(schemaDir, filepath.FromSlash(schema), "contract.txt")
	want, err := os.ReadFile(file)
	if os.Getenv(updateSchemaEnv) != "" {
		if err == nil && got != string(want) && !(additive && onlyNewFields(string(want), got)) {
			t.Fatalf("the contract of schema %q changed in more than new fields; %s stays as it is. A new schema needs "+
				"its own contract: see \"Schema guard\" in tests/README.md.\n%s", schema, file, lineDiff(string(want), got))
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err != nil {
		t.Fatalf("schema %q has no recorded contract (%v). A new schema needs one: see \"Schema guard\" in tests/README.md", schema, err)
	}
	if got == string(want) {
		return
	}
	if additive && onlyNewFields(string(want), got) {
		t.Errorf("the contract of schema %q has new fields that %s does not record. Record them: see \"Schema guard\" in "+
			"tests/README.md.\n%s", schema, file, lineDiff(string(want), got))
		return
	}
	t.Errorf("the contract changed, but the schema is still %q. A change of a stored form needs a new schema "+
		"and a migration of the stored data (dec-session-schema): see \"Schema guard\" in tests/README.md. "+
		"Do not change %s.\n%s", schema, file, lineDiff(string(want), got))
}

// onlyNewFields reports whether got is want plus new fields, and nothing else: no line of want is
// gone or changed, and every new line is a field. A reader ignores a field it does not know, and
// a file without the field stays valid, so a new field keeps stored records usable in both
// directions. A new enum value or message does not: an older reader cannot read it.
func onlyNewFields(want, got string) bool {
	for _, l := range strings.Split(lineDiff(want, got), "\n") {
		if !strings.HasPrefix(l, "+ field ") {
			return false
		}
	}
	return true
}

// lineDiff lists the lines that only one of the texts has.
func lineDiff(want, got string) string {
	has := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
			m[l] = true
		}
		return m
	}
	w, g := has(want), has(got)
	var out []string
	for l := range w {
		if !g[l] {
			out = append(out, "- "+l)
		}
	}
	for l := range g {
		if !w[l] {
			out = append(out, "+ "+l)
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

// The contract of the session events is the one recorded for the schema of this code. Whoever
// changes an event, a field, a JSON name or an event type must give the session a new schema.
func TestSchemaGuardSessionContract(t *testing.T) {
	t.Parallel()
	checkRecorded(t, sessionstreamv1.Schema, contractText((&sessionstreamv1.Event{}).ProtoReflect().Descriptor(), (&sessionstreamv1.SignedTreeHead{}).ProtoReflect().Descriptor())+eventTypesText(), false)
}

// The stored form of every record type is the one recorded for its schema. A record schema may
// grow by fields; the recorded form then grows with it (onlyNewFields).
func TestSchemaGuardRecordContracts(t *testing.T) {
	t.Parallel()
	records := map[string]protoreflect.MessageDescriptor{
		check.SchemaDecision: (&decisionv1.Decision{}).ProtoReflect().Descriptor(),
		check.SchemaMinutes:  (&minutesv1.Minutes{}).ProtoReflect().Descriptor(),
		check.SchemaNote:     (&notev1.Note{}).ProtoReflect().Descriptor(),
		check.SchemaIngest:   (&ingestv1.IngestState{}).ProtoReflect().Descriptor(),
	}
	for _, schema := range check.Schemas() {
		rec, ok := records[schema]
		if !ok {
			t.Errorf("schema %q of the records has no contract in this test", schema)
			continue
		}
		checkRecorded(t, schema, contractText(rec), true)
	}
}

// sessionSchemaRevision splits the schema of this code into its name and its revision.
func sessionSchemaRevision(t *testing.T) (string, int) {
	t.Helper()
	name, rev, ok := strings.Cut(sessionstreamv1.Schema, "/")
	n, err := strconv.Atoi(rev)
	if !ok || err != nil {
		t.Fatalf("schema %q is not <name>/<revision>", sessionstreamv1.Schema)
	}
	return name, n
}

// A stored session of every schema since firstSessionRevision stays usable with this code: every
// stored line is read and written back unchanged, the leaves of its events give the root hash
// that the hub of that schema signed, and the signature verifies. So a migration can keep the
// events as they are. A new schema needs its own stored session.
func TestSchemaGuardStoredSessions(t *testing.T) {
	t.Parallel()
	name, current := sessionSchemaRevision(t)
	if os.Getenv(updateSchemaEnv) != "" {
		writeStoredSession(t, filepath.Join(schemaDir, filepath.FromSlash(sessionstreamv1.Schema)))
	}
	type stored struct{ schema, dir string }
	var sessions []stored
	for rev := firstSessionRevision; rev <= current; rev++ {
		schema := name + "/" + strconv.Itoa(rev)
		sessions = append(sessions, stored{schema, filepath.Join(schemaDir, filepath.FromSlash(schema))})
	}
	// Schema 1 had a second line form: artifact.shown, before the payload got its new name.
	sessions = append(sessions, stored{oldLineSchema, oldLineDir})
	for _, s := range sessions {
		schema, dir := s.schema, s.dir
		// Every older schema has its migration to the schema of this code. migration_test.go runs
		// it on the stored session.
		if schema != sessionstreamv1.Schema && !sessionstreamv1.MigratesToSchema(schema) {
			t.Errorf("schema %q has no migration to schema %q (sessionstreamv1.Migrations): see \"Schema guard\" in tests/README.md",
				schema, sessionstreamv1.Schema)
		}
		data, err := os.ReadFile(filepath.Join(dir, "tree-head.yaml"))
		if err != nil {
			t.Errorf("schema %q has no stored session (%v): see \"Schema guard\" in tests/README.md", schema, err)
			continue
		}
		head, err := logfile.UnmarshalTreeHead(data)
		if err != nil {
			t.Errorf("schema %q: tree head: %v", schema, err)
			continue
		}
		if head.GetSchema() != schema {
			t.Errorf("%s holds a session of schema %q", dir, head.GetSchema())
		}
		if err := merkle.VerifyTreeHeadSignature(head, head.GetPublicKey()); err != nil {
			t.Errorf("schema %q: the signature of the stored tree head: %v", schema, err)
		}
		log, err := os.ReadFile(filepath.Join(dir, "log.jsonl"))
		if err != nil {
			t.Errorf("schema %q: %v", schema, err)
			continue
		}
		var evs []*sessionstreamv1.Event
		for i, line := range bytes.SplitAfter(log, []byte("\n")) {
			if len(line) == 0 {
				continue
			}
			ev, err := logfile.UnmarshalLine(line)
			if err != nil {
				t.Errorf("schema %q: this code does not read stored line %d: %v\n%s", schema, i+1, err, line)
				continue
			}
			again, err := logfile.MarshalLine(ev)
			if dir == oldLineDir && ev.GetType() == "artifact.shown" {
				// Read, but written with the new name of the payload.
				again = line
			}
			if err != nil || !bytes.Equal(again, line) {
				t.Errorf("schema %q: this code writes stored line %d in another form (%v)\nstored:  %swritten: %s", schema, i+1, err, line, again)
			}
			evs = append(evs, ev)
		}
		if len(evs) != int(head.GetTreeSize()) {
			t.Errorf("schema %q: %d events read, the tree head has %d", schema, len(evs), head.GetTreeSize())
			continue
		}
		leaves, err := merkle.LeafHashes(head.GetSessionId(), evs)
		if err != nil {
			t.Errorf("schema %q: %v", schema, err)
			continue
		}
		if !bytes.Equal(merkle.RootHash(leaves), head.GetRootHash()) {
			t.Errorf("schema %q: the leaves of the stored events changed: they do not give the signed root hash", schema)
		}
	}
}

// writeStoredSession holds a session on a hub of this code and writes its log and its tree head
// to dir. Add a command here when the contract gets a new event that a participant can cause.
func writeStoredSession(t *testing.T, dir string) {
	t.Helper()
	m := newMeeting(t)
	ada := m.join("Ada", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN)
	bot := m.join("Bot", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT)
	secret := m.say(ada, "Secret budget.")
	heard := m.say(ada, "Public remark with ümlaut.")
	id := coreapi.NewCommandID
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(m.s(bot).CorrectUtterance(m.ctx(), &sessioncommandsv1.CorrectUtteranceRequest{SessionId: m.sid, CommandId: id(), ParticipantId: bot, UtteranceEventId: heard.GetId(), Text: "Public remark with umlaut."}))
	must(m.s(ada).MarkOffTheRecord(m.ctx(), &sessioncommandsv1.MarkOffTheRecordRequest{SessionId: m.sid, CommandId: id(), ParticipantId: ada, UtteranceEventId: secret.GetId()}))
	must(m.s(bot).RaiseHand(m.ctx(), &sessioncommandsv1.RaiseHandRequest{SessionId: m.sid, CommandId: id(), ParticipantId: bot, Topic: "budget"}))
	must(m.s(bot).UpdateMinutes(m.ctx(), &sessioncommandsv1.UpdateMinutesRequest{SessionId: m.sid, CommandId: id(), ParticipantId: bot, Text: "- budget"}))
	must(m.s(bot).FocusArtifact(m.ctx(), &sessioncommandsv1.FocusArtifactRequest{SessionId: m.sid, CommandId: id(), ParticipantId: bot, ArtifactId: "slides/42"}))
	must(m.s(ada).Pause(m.ctx(), &sessioncommandsv1.PauseRequest{SessionId: m.sid, CommandId: id(), ParticipantId: ada}))
	must(m.s(ada).Resume(m.ctx(), &sessioncommandsv1.ResumeRequest{SessionId: m.sid, CommandId: id(), ParticipantId: ada}))
	must(m.s(bot).Leave(m.ctx(), &sessioncommandsv1.LeaveRequest{SessionId: m.sid, CommandId: id(), ParticipantId: bot}))
	m.end(ada)
	var log []byte
	for _, ev := range m.events() {
		line, err := logfile.MarshalLine(ev)
		if err != nil {
			t.Fatal(err)
		}
		log = append(log, line...)
	}
	head, err := logfile.MarshalTreeHead(m.head(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"log.jsonl": log, "tree-head.yaml": head} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
