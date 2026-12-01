package contract

// Contract tests of the migration of a session to the schema of the hub (dec-session-schema)
// through if-session-commands and if-session-stream. The sessions of the older schemas are the
// stored sessions of the schema guard (testdata/schema, see schema_guard_test.go): a hub of that
// schema wrote them. The test puts one into the archive of a stopped hub and signs its tree head
// again with the signing key file of that hub, with the old schema. Ada and Bot took part in them.

import (
	"bytes"
	"crypto/ed25519"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	minutesv1 "github.com/mrsimpson/agentic-office/hub/records/minutes/api"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/logfile"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/merkle"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// oldSession is a session of an older schema in the archive of a hub.
type oldSession struct {
	srv      *contracttest.Hub
	ada, bot *contracttest.Actor
	sid      string
	key      ed25519.PublicKey
	// events and head are the stored log and its tree head, signed by the hub with the old schema.
	events []*sessionstreamv1.Event
	head   *sessionstreamv1.SignedTreeHead
	// all is the whole stored log, also the events after keep.
	all []*sessionstreamv1.Event
	// steps is the number of migrations from the schema of the session to the schema of the hub.
	steps int
}

// startWithOldSession starts a hub whose archive holds the stored session of dir. keep, if not 0,
// keeps only the first events, so that the session has not ended. complete says whether the
// archive holds every event: if not, the hub waits for the copies of peers.
func startWithOldSession(t *testing.T, dir string, keep int, complete bool, args ...string) *oldSession {
	t.Helper()
	srv := contracttest.StartHub(t, nil, "-archive-interval", "1h")
	o := &oldSession{srv: srv, ada: srv.Participant(t, "ada", "Ada", human), bot: srv.Participant(t, "bot", "Bot", agent)}
	if code, err := srv.Stop(10 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: exit %d, %v", code, err)
	}
	headData, err := os.ReadFile(filepath.Join(dir, "tree-head.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := logfile.UnmarshalTreeHead(headData)
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(dir, "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if o.events, err = logfile.UnmarshalLines(log); err != nil {
		t.Fatal(err)
	}
	o.all = o.events
	if keep > 0 {
		o.events = o.events[:keep]
		log = bytes.Join(bytes.SplitAfter(log, []byte("\n"))[:keep], nil)
	}
	o.sid = stored.GetSessionId()
	leaves, err := merkle.LeafHashes(o.sid, o.events)
	if err != nil {
		t.Fatal(err)
	}
	o.head = merkle.SignTreeHead(signingKey(t, srv), stored.GetSchema(), o.sid, leaves)
	if keep == 0 && !bytes.Equal(o.head.GetRootHash(), stored.GetRootHash()) {
		t.Fatalf("the stored session of %s does not give its root hash", dir)
	}
	head, err := logfile.MarshalTreeHead(o.head)
	if err != nil {
		t.Fatal(err)
	}
	contracttest.Edit(t, srv.SessionLogsDir(), "Test: a session of schema "+stored.GetSchema(), func(work string) {
		contracttest.WriteFile(t, work, contracttest.ArchivedSessionDir(o.sid)+"/log.jsonl", string(log))
		contracttest.WriteFile(t, work, contracttest.ArchivedSessionDir(o.sid)+"/tree-head.yaml", string(head))
		contracttest.WriteFile(t, work, "sessions/+state.yaml", fmt.Sprintf("complete: %t\n", complete))
	})
	for schema := stored.GetSchema(); schema != sessionstreamv1.Schema; o.steps++ {
		next, ok := sessionstreamv1.NextSchema(schema)
		if !ok {
			t.Fatalf("no migration from schema %q", schema)
		}
		schema = next
	}
	o.restart(t, args...)
	return o
}

func (o *oldSession) restart(t *testing.T, args ...string) {
	t.Helper()
	select {
	case <-o.srv.Done():
	default:
		if code, err := o.srv.Stop(10 * time.Second); err != nil || code != 0 {
			t.Fatalf("stop: exit %d, %v", code, err)
		}
	}
	o.srv = contracttest.StartHubIn(t, o.srv.DataDir, o.srv.AdminKey, nil, append([]string{"-archive-interval", "1h"}, args...)...)
	o.ada, o.bot = o.srv.WithKey(t, o.ada.Key), o.srv.WithKey(t, o.bot.Key)
	o.key = hubKey(t, o.ada.Commands)
}

func (o *oldSession) log(t *testing.T) []*sessionstreamv1.Event {
	t.Helper()
	res, err := o.ada.Stream.GetEvents(testCtx(t), &sessionstreamv1.GetEventsRequest{SessionId: o.sid})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetEvents()
}

func (o *oldSession) treeHead(t *testing.T) *sessionstreamv1.SignedTreeHead {
	t.Helper()
	res, err := o.ada.Commands.GetTreeHead(testCtx(t), &sessioncommandsv1.GetTreeHeadRequest{SessionId: o.sid})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetTreeHead()
}

// migrations returns the session.migrated events of a log.
func migrations(evs []*sessionstreamv1.Event) []*sessionstreamv1.Event {
	var out []*sessionstreamv1.Event
	for _, ev := range evs {
		if ev.GetSessionMigrated() != nil {
			out = append(out, ev)
		}
	}
	return out
}

// storedSessions are the stored sessions of every older schema, by the name of the test.
func storedSessions(t *testing.T) map[string]string {
	t.Helper()
	name, current := sessionSchemaRevision(t)
	out := map[string]string{"schema 1 with artifact.shown": oldLineDir}
	for rev := firstSessionRevision; rev < current; rev++ {
		out["schema "+string(rune('0'+rev))] = filepath.Join(schemaDir, filepath.FromSlash(name), string(rune('0'+rev)))
	}
	return out
}

// An ended session of every older schema migrates to the schema of the hub with the first write.
// A read does not migrate it. The migration appends one session.migrated event per step and keeps
// every stored event. After it, the session can be deleted, restored and trimmed, its copy
// verifies, a peer with the old tree head can follow the step, a later write migrates nothing,
// and the session stays migrated over a restart.
func TestMigrationOfAnEndedSession(t *testing.T) {
	t.Parallel()
	for name, dir := range storedSessions(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := startWithOldSession(t, dir, 0, true)
			n := len(o.events)

			// A read leaves the session as it is.
			if got := o.log(t); len(got) != n {
				t.Fatalf("read: %d events, want %d", len(got), n)
			}
			if h := o.treeHead(t); h.GetSchema() != o.head.GetSchema() || h.GetTreeSize() != uint32(n) {
				t.Fatalf("a read changed the session: head %v", h)
			}

			// A command that the session does not take leaves it as it is: an ended session takes
			// no running minutes.
			_, err := o.ada.Commands.UpdateMinutes(testCtx(t), &sessioncommandsv1.UpdateMinutesRequest{SessionId: o.sid,
				CommandId: coreapi.NewCommandID(), ParticipantId: "ada", Text: "Too late."})
			wantCode(t, "running minutes in an ended session", err, connect.CodeFailedPrecondition)
			if h := o.treeHead(t); h.GetSchema() != o.head.GetSchema() || h.GetTreeSize() != uint32(n) {
				t.Fatalf("a refused command changed the session: head %v", h)
			}

			// The first write migrates: here the delete of a participant who took part.
			del, err := o.ada.Commands.DeleteSession(testCtx(t), &sessioncommandsv1.DeleteSessionRequest{SessionId: o.sid,
				CommandId: coreapi.NewCommandID(), ParticipantId: "ada"})
			if err != nil {
				t.Fatalf("delete a session of an older schema: %v", err)
			}
			if id := del.GetResult().GetEvent().GetId(); id != uint32(n+o.steps+1) {
				t.Fatalf("session.deleted has ID %d, want %d (after %d migrations)", id, n+o.steps+1, o.steps)
			}
			evs := o.log(t)
			for i, ev := range o.events {
				// A reader gets a placeholder for a sentence off the record, with the same leaf.
				was, err1 := merkle.EventLeafHash(ev)
				is, err2 := merkle.EventLeafHash(evs[i])
				if err1 != nil || err2 != nil || !bytes.Equal(was, is) || ev.GetType() != evs[i].GetType() {
					t.Fatalf("the migration changed event %d", ev.GetId())
				}
			}
			migs := migrations(evs)
			if len(migs) != o.steps {
				t.Fatalf("%d migrations, want %d", len(migs), o.steps)
			}
			schema := o.head.GetSchema()
			for i, ev := range migs {
				m := ev.GetSessionMigrated()
				next, _ := sessionstreamv1.NextSchema(schema)
				if ev.GetId() != uint32(n+i+1) || ev.GetType() != events.SessionMigrated || ev.GetActorParticipantId() != "" ||
					m.GetFromTreeHead().GetSchema() != schema || m.GetSchema() != next || m.GetFromTreeHead().GetTreeSize() != uint32(n+i) {
					t.Fatalf("migration %d: %v", i+1, ev)
				}
				if err := merkle.VerifyTreeHeadSignature(m.GetFromTreeHead(), o.key); err != nil {
					t.Fatalf("old tree head of migration %d: %v", i+1, err)
				}
				schema = next
			}
			if !bytes.Equal(migs[0].GetSessionMigrated().GetFromTreeHead().GetRootHash(), o.head.GetRootHash()) {
				t.Fatal("the first migration does not carry the stored tree head")
			}

			// The copy verifies with the new head, and every head has the schema of the hub.
			head := o.treeHead(t)
			if head.GetSchema() != sessionstreamv1.Schema {
				t.Fatalf("head after the migration has schema %q", head.GetSchema())
			}
			if err := merkle.VerifyEvents(evs, head, o.key); err != nil {
				t.Fatalf("verify the migrated copy: %v", err)
			}

			// A peer with the old head follows the step with the migrations of the log.
			cons, err := o.ada.Commands.GetConsistencyProof(testCtx(t), &sessioncommandsv1.GetConsistencyProofRequest{SessionId: o.sid, FirstSize: uint32(n)})
			if err != nil {
				t.Fatal(err)
			}
			if err := merkle.VerifyMigratedConsistency(o.head, head, cons.GetHashes(), migs, o.key); err != nil {
				t.Fatalf("follow the migration from the old head: %v", err)
			}
			wantSchemaError(t, "old and new head without the migrations", merkle.VerifyMigratedConsistency(o.head, head, cons.GetHashes(), nil, o.key))
			wantSchemaError(t, "old and new head as heads of one schema", merkle.VerifyTreeHeadConsistency(o.head, head, cons.GetHashes(), o.key))
			wantSchemaError(t, "only the last migration", merkle.VerifyMigratedConsistency(o.head, head, cons.GetHashes(), migs[1:], o.key))
			forged := proto.Clone(migs[0]).(*sessionstreamv1.Event)
			forged.GetSessionMigrated().GetFromTreeHead().Schema = otherSchema
			wantVerifyError(t, "a migration with a changed old head",
				merkle.VerifyMigratedConsistency(resign(o.head, otherSchema, signingKey(t, o.srv)), head, cons.GetHashes(),
					append([]*sessionstreamv1.Event{forged}, migs[1:]...), o.key))
			// A copy with a changed migration does not verify.
			changed := append([]*sessionstreamv1.Event(nil), evs...)
			changed[n] = forged
			wantVerifyError(t, "a copy with a changed migration", merkle.VerifyEvents(changed, head, o.key))

			// Restore and trim work, and no write migrates again.
			if _, err := o.ada.Commands.RestoreSession(testCtx(t), &sessioncommandsv1.RestoreSessionRequest{SessionId: o.sid,
				CommandId: coreapi.NewCommandID(), ParticipantId: "ada"}); err != nil {
				t.Fatalf("restore after the migration: %v", err)
			}
			if _, err := o.ada.Commands.TrimSession(testCtx(t), &sessioncommandsv1.TrimSessionRequest{SessionId: o.sid,
				CommandId: coreapi.NewCommandID(), ParticipantId: "ada", LastEventId: 3}); err != nil {
				t.Fatalf("trim after the migration: %v", err)
			}
			if got := o.log(t); len(got) != n+o.steps+3 || len(migrations(got)) != o.steps {
				t.Fatalf("after delete, restore and trim: %d events with %d migrations, want %d with %d",
					len(got), len(migrations(got)), n+o.steps+3, o.steps)
			}

			// The archive holds the migrated session, and it stays migrated over a restart.
			repo := o.srv.SessionLogsDir()
			c := contracttest.SessionCommits(t, repo, o.sid)
			if a := contracttest.ReadArchivedSession(t, repo, o.sid, c[len(c)-1]); a.Head.GetSchema() != sessionstreamv1.Schema || len(a.Events) != n+o.steps+3 {
				t.Fatalf("archive: schema %q, %d events", a.Head.GetSchema(), len(a.Events))
			}
			o.restart(t)
			evs = o.log(t)
			if err := merkle.VerifyEvents(evs, o.treeHead(t), o.key); err != nil {
				t.Fatalf("verify after a restart: %v", err)
			}
			if _, err := o.ada.Commands.DeleteSession(testCtx(t), &sessioncommandsv1.DeleteSessionRequest{SessionId: o.sid,
				CommandId: coreapi.NewCommandID(), ParticipantId: "ada"}); err != nil {
				t.Fatalf("delete after a restart: %v", err)
			}
			if got := o.log(t); len(got) != len(evs)+1 || len(migrations(got)) != o.steps {
				t.Fatalf("a write after a restart: %d events with %d migrations", len(got), len(migrations(got)))
			}
		})
	}
}

func (o *oldSession) say(t *testing.T, text string) error {
	t.Helper()
	_, err := o.ada.Commands.SubmitUtterance(testCtx(t), &sessioncommandsv1.SubmitUtteranceRequest{SessionId: o.sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: "ada", Text: text, Modality: sessionstreamv1.Modality_MODALITY_TEXT})
	return err
}

// runningDir is a stored session of an older schema; its first runningEvents events are a
// session that has not ended.
var runningDir = filepath.Join(schemaDir, "office.sessionstream.v1", "2")

const runningEvents = 5

// A session of an older schema that still has participants in it does not go on: with the first
// write, the hub ends it and migrates it. The command itself fails, because the session has ended. After
// that the session is an ended session of the schema of the hub.
func TestMigrationEndsARunningSession(t *testing.T) {
	t.Parallel()
	o := startWithOldSession(t, runningDir, runningEvents, true)
	if got := o.log(t); len(got) != runningEvents {
		t.Fatalf("read: %d events, want %d", len(got), runningEvents)
	}
	wantCode(t, "a command in a running session of an older schema", o.say(t, "After the update."), connect.CodeFailedPrecondition)
	evs := o.log(t)
	if len(evs) != runningEvents+1+o.steps {
		t.Fatalf("%d events, want %d: the stored ones, session.ended and %d migrations", len(evs), runningEvents+1+o.steps, o.steps)
	}
	end := evs[runningEvents]
	if end.GetType() != events.SessionEnded || end.GetActorParticipantId() != "" ||
		end.GetSessionEnded().GetTreeHead().GetSchema() != o.head.GetSchema() ||
		!bytes.Equal(end.GetSessionEnded().GetTreeHead().GetRootHash(), o.head.GetRootHash()) {
		t.Fatalf("the hub did not end the session with its old head: %v", end)
	}
	if len(migrations(evs)) != o.steps {
		t.Fatalf("%d migrations, want %d", len(migrations(evs)), o.steps)
	}
	if err := merkle.VerifyEvents(evs, o.treeHead(t), o.key); err != nil {
		t.Fatal(err)
	}
	// The same command again changes nothing more.
	wantCode(t, "a second command", o.say(t, "Again."), connect.CodeFailedPrecondition)
	if got := o.log(t); len(got) != len(evs) {
		t.Fatalf("a second command changed the log: %d events, want %d", len(got), len(evs))
	}
	if _, err := o.ada.Commands.DeleteSession(testCtx(t), &sessioncommandsv1.DeleteSessionRequest{SessionId: o.sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: "ada"}); err != nil {
		t.Fatalf("delete the session that the hub ended: %v", err)
	}
}

// While the hub restores a running session of an older schema, it takes the copy of a peer with
// a tree head of that schema, so the events that only peers hold are not lost. The next write
// ends and migrates the session with these events. After the migration, the hub takes no copy of
// the old schema any more.
func TestMigrationTakesTheCopyOfAPeerFirst(t *testing.T) {
	t.Parallel()
	o := startWithOldSession(t, runningDir, runningEvents, false, "-restore-wait", "1h")
	wantCode(t, "a command while the hub waits for peers", o.say(t, "Too early."), connect.CodeUnavailable)
	copyOf := func(n int) *sessioncommandsv1.OfferLogRequest {
		leaves, err := merkle.LeafHashes(o.sid, o.all[:n])
		if err != nil {
			t.Fatal(err)
		}
		return &sessioncommandsv1.OfferLogRequest{SessionId: o.sid, Events: o.all[:n],
			TreeHead: merkle.SignTreeHead(signingKey(t, o.srv), o.head.GetSchema(), o.sid, leaves)}
	}
	// The peer holds one event more than the archive. (The stored session wrote its minutes
	// later; the hub of this test has no staging area for them.)
	const held = runningEvents + 1
	res, err := o.ada.Commands.OfferLog(testCtx(t), copyOf(held))
	if err != nil || !res.GetAccepted() || res.GetTreeHead().GetSchema() != o.head.GetSchema() {
		t.Fatalf("offer a copy of the old schema while the hub restores: %v, %v", res, err)
	}
	wantCode(t, "a command after the copy", o.say(t, "After the update."), connect.CodeFailedPrecondition)
	evs := o.log(t)
	if len(evs) != held+1+o.steps || evs[held].GetType() != events.SessionEnded || len(migrations(evs)) != o.steps {
		t.Fatalf("%d events with %d migrations, want %d with %d after the copy of the peer",
			len(evs), len(migrations(evs)), held+1+o.steps, o.steps)
	}
	if err := merkle.VerifyEvents(evs, o.treeHead(t), o.key); err != nil {
		t.Fatal(err)
	}
	_, err = o.ada.Commands.OfferLog(testCtx(t), copyOf(held+1))
	wantSchemaRefused(t, "a copy of the old schema after the migration", err, o.head.GetSchema())
}

// What an ended session of an older schema created stays open for work. Its staged minutes can be
// changed; that does not touch the log, so the session keeps its schema. A new document of the
// session writes a notice to the log, so it migrates the session first. The session ran on this
// hub, so it has its staging area; the test only signs its stored tree head with the schema
// before the one of the hub.
func TestMigrationKeepsTheMinutesChangeable(t *testing.T) {
	t.Parallel()
	previous := ""
	for _, m := range sessionstreamv1.Migrations {
		if m.To == sessionstreamv1.Schema {
			previous = m.From
		}
	}
	args := []string{"-release-grace-period", "1h", "-archive-interval", "1h"}
	m := newMeetingArgs(t, args...)
	ada := m.join("Ada", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN)
	if _, err := m.s(ada).UpdateMinutes(m.ctx(), &sessioncommandsv1.UpdateMinutesRequest{SessionId: m.sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: ada, Text: "# Minutes\n\nDraft"}); err != nil {
		t.Fatal(err)
	}
	m.end(ada)
	if code, err := m.srv.Stop(10 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: exit %d, %v", code, err)
	}
	repo := m.srv.SessionLogsDir()
	c := contracttest.SessionCommits(t, repo, m.sid)
	stored := contracttest.ReadArchivedSession(t, repo, m.sid, c[len(c)-1])
	head, err := logfile.MarshalTreeHead(resign(stored.Head, previous, signingKey(t, m.srv)))
	if err != nil {
		t.Fatal(err)
	}
	contracttest.Edit(t, repo, "Test: a session of schema "+previous, func(work string) {
		contracttest.WriteFile(t, work, contracttest.ArchivedSessionDir(m.sid)+"/tree-head.yaml", string(head))
	})
	m.start(nil, args...)
	m.reader = m.srv.WithKey(t, m.reader.Key)

	got, err := m.a(ada).Minutes.GetMinutes(m.ctx(), &minutesv1.GetMinutesRequest{SessionId: m.sid})
	if err != nil {
		t.Fatal(err)
	}
	if h := m.head(0); h.GetSchema() != previous {
		t.Fatalf("reading the minutes migrated the session: schema %q", h.GetSchema())
	}
	cm, err := m.a(ada).Minutes.ChangeMinutes(m.ctx(), &minutesv1.ChangeMinutesRequest{CommandId: coreapi.NewCommandID(),
		Id: got.GetMinutes().GetId(), SessionId: m.sid, Text: "# Minutes\n\nFinal", AuthorParticipantId: ada})
	if err != nil || cm.GetMinutes().GetText() != "# Minutes\n\nFinal" {
		t.Fatalf("change the minutes of a session of an older schema: %v, %v", cm, err)
	}
	n := len(stored.Events)
	if h := m.head(0); h.GetSchema() != previous || h.GetTreeSize() != uint32(n) {
		t.Fatalf("the change of the minutes changed the log: %v", h)
	}
	m.stageDocument(ada, "documents/plan.md", "# Plan\n")
	evs := m.events()
	if len(evs) != n+2 || evs[n].GetType() != events.SessionMigrated || evs[n+1].GetType() != events.ArtifactCreated {
		t.Fatalf("after a new document: %d events, want the %d stored ones, session.migrated and artifact.created", len(evs), n)
	}
	if err := merkle.VerifyEvents(evs, m.head(0), hubKey(t, m.reader.Commands)); err != nil {
		t.Fatal(err)
	}
}

// A session of an older schema that has not ended and has no participant in it migrates and goes
// on: nobody follows it with the old schema. Here everyone left; the same holds for an imported
// conversation, whose speakers are not participants. The session ran on this hub; the test only
// signs its stored tree head with the schema before the one of the hub.
func TestMigrationKeepsASessionWithoutParticipantsRunning(t *testing.T) {
	t.Parallel()
	previous := ""
	for _, m := range sessionstreamv1.Migrations {
		if m.To == sessionstreamv1.Schema {
			previous = m.From
		}
	}
	m := newMeetingArgs(t, "-archive-interval", "1h")
	// An agent: a session ends when its last human member leaves (dec-end-with-last-member), and
	// this session must stay open with nobody in it.
	ada := m.join("Ada", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT)
	m.say(ada, "Before the update.")
	if _, err := m.s(ada).Leave(m.ctx(), &sessioncommandsv1.LeaveRequest{SessionId: m.sid, CommandId: coreapi.NewCommandID(), ParticipantId: ada}); err != nil {
		t.Fatal(err)
	}
	if code, err := m.srv.Stop(10 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: exit %d, %v", code, err)
	}
	repo := m.srv.SessionLogsDir()
	c := contracttest.SessionCommits(t, repo, m.sid)
	stored := contracttest.ReadArchivedSession(t, repo, m.sid, c[len(c)-1])
	head, err := logfile.MarshalTreeHead(resign(stored.Head, previous, signingKey(t, m.srv)))
	if err != nil {
		t.Fatal(err)
	}
	contracttest.Edit(t, repo, "Test: a session of schema "+previous, func(work string) {
		contracttest.WriteFile(t, work, contracttest.ArchivedSessionDir(m.sid)+"/tree-head.yaml", string(head))
	})
	m.start(nil, "-archive-interval", "1h")
	m.reader = m.srv.WithKey(t, m.reader.Key)

	if _, err := m.a(ada).Commands.Join(m.ctx(), &sessioncommandsv1.JoinRequest{SessionId: m.sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatalf("join a session of an older schema without participants: %v", err)
	}
	m.say(ada, "After the update.")
	evs := m.events()
	n := len(stored.Events)
	if len(evs) != n+3 || evs[n].GetType() != events.SessionMigrated || evs[n+1].GetType() != events.ParticipantJoined ||
		evs[n+2].GetType() != events.UtteranceFinal {
		t.Fatalf("%d events, want the %d stored ones, session.migrated, the join and the utterance", len(evs), n)
	}
	if h := m.head(0); h.GetSchema() != sessionstreamv1.Schema {
		t.Fatalf("head has schema %q", h.GetSchema())
	}
	if err := merkle.VerifyEvents(evs, m.head(0), hubKey(t, m.reader.Commands)); err != nil {
		t.Fatal(err)
	}
}
