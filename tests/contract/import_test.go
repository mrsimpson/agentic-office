package contract

// Contract tests of the session import (if-session-import, dec-session-import), realized by the
// meeting session. They start the real office-hub and use only the Connect clients of the
// session import, the session commands and stream, the records and the archive on disk.

import (
	"strings"
	"testing"
	"time"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"

	"connectrpc.com/connect/v2"
	"golang.org/x/net/html"
	"google.golang.org/protobuf/types/known/timestamppb"

	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	decisionv1 "github.com/mrsimpson/agentic-office/hub/records/decision/api"
	minutesv1 "github.com/mrsimpson/agentic-office/hub/records/minutes/api"
	notev1 "github.com/mrsimpson/agentic-office/hub/records/note/api"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	sessionimportv1 "github.com/mrsimpson/agentic-office/hub/session/importapi"
	sessionlistv1 "github.com/mrsimpson/agentic-office/hub/session/listapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/merkle"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

const (
	pHuman = sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN
	pAgent = sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT
	mText  = sessionstreamv1.Modality_MODALITY_TEXT
	mVoice = sessionstreamv1.Modality_MODALITY_VOICE
)

// importer is a participant who imports into one session.
type importer struct {
	t   *testing.T
	a   *contracttest.Actor
	sid string
}

func newImporter(t *testing.T, srv *contracttest.Hub, pid string) *importer {
	t.Helper()
	return &importer{t: t, a: srv.Participant(t, pid, pid, agent), sid: "imp-" + coreapi.NewCommandID()}
}

// page sends one page with a new command ID. The caller sets everything but the IDs.
func (im *importer) page(req *sessionimportv1.ImportConversationRequest) (*sessionimportv1.ImportConversationResponse, error) {
	if req.SessionId == "" {
		req.SessionId = im.sid
	}
	if req.CommandId == "" {
		req.CommandId = coreapi.NewCommandID()
	}
	if req.ParticipantId == "" {
		req.ParticipantId = im.a.ParticipantID
	}
	return im.a.Import.ImportConversation(testCtx(im.t), req)
}

func (im *importer) ok(req *sessionimportv1.ImportConversationRequest) *sessionimportv1.ImportConversationResponse {
	im.t.Helper()
	res, err := im.page(req)
	if err != nil {
		im.t.Fatalf("import page: %v", err)
	}
	return res
}

func (im *importer) fails(code connect.Code, req *sessionimportv1.ImportConversationRequest) {
	im.t.Helper()
	if _, err := im.page(req); connect.CodeOf(err) != code {
		im.t.Fatalf("import page: want %v, got %v", code, err)
	}
}

func (im *importer) events() []*sessionstreamv1.Event {
	im.t.Helper()
	res, err := im.a.Stream.GetEvents(testCtx(im.t), &sessionstreamv1.GetEventsRequest{SessionId: im.sid, Limit: 1000})
	if err != nil {
		im.t.Fatal(err)
	}
	return res.GetEvents()
}

func conversation() *sessionimportv1.Conversation {
	return &sessionimportv1.Conversation{Source: "Chat export, #design", Title: "Design review"}
}

func people() []*sessionimportv1.ImportedParticipant {
	return []*sessionimportv1.ImportedParticipant{
		{Key: "ada", DisplayName: "Ada", Kind: pHuman},
		{Key: "claude", DisplayName: "Claude", Kind: pAgent},
	}
}

func utt(speaker, text string) *sessionimportv1.ImportedUtterance {
	return &sessionimportv1.ImportedUtterance{Speaker: speaker, Text: text, Modality: mText}
}

// TestImportInPages: a conversation in three pages becomes a marked session. Its first event is
// session.imported with the source, the speakers join as imported participants, the utterances
// keep their order and time, and import.completed ends the import. Every event carries the
// command ID of its page and the importer as actor. The stream, the events after a cursor and
// the archive deliver the same log, and the signed tree heads cover it. A repeated page stores
// nothing new.
func TestImportInPages(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil, "-archive-interval", "1h")
	im := newImporter(t, srv, "importer")
	spoken := time.Date(2026, 11, 6, 10, 0, 0, 0, time.UTC)

	p1 := &sessionimportv1.ImportConversationRequest{CommandId: coreapi.NewCommandID(), Conversation: conversation(),
		Participants: people(), Utterances: []*sessionimportv1.ImportedUtterance{
			{Speaker: "ada", Text: "Shall we ship the import?", Modality: mVoice, Time: timestamppb.New(spoken)},
			utt("claude", "Yes, with contract tests."),
		}}
	r1 := im.ok(p1)
	// session.imported, two participants, two utterances.
	if r1.GetFirstEventId() != 1 || r1.GetLastEventId() != 5 || r1.GetDuplicate() || r1.GetComplete() {
		t.Fatalf("first page: %v", r1)
	}
	again, err := im.page(p1)
	if err != nil || !again.GetDuplicate() || again.GetFirstEventId() != 1 || again.GetLastEventId() != 5 {
		t.Fatalf("repeated first page: %v, %v", again, err)
	}
	r2 := im.ok(&sessionimportv1.ImportConversationRequest{
		Participants: []*sessionimportv1.ImportedParticipant{{Key: "bo", DisplayName: "Bo", Kind: pHuman}},
		Utterances:   []*sessionimportv1.ImportedUtterance{utt("bo", "Agreed."), utt("ada", "Then it is decided.")}})
	if r2.GetFirstEventId() != 6 || r2.GetLastEventId() != 8 {
		t.Fatalf("second page: %v", r2)
	}
	r3 := im.ok(&sessionimportv1.ImportConversationRequest{Complete: true})
	if r3.GetFirstEventId() != 9 || r3.GetLastEventId() != 9 || !r3.GetComplete() {
		t.Fatalf("last page: %v", r3)
	}

	evs := im.events()
	wantTypes := []string{events.SessionImported, events.ParticipantJoined, events.ParticipantJoined, events.UtteranceFinal,
		events.UtteranceFinal, events.ParticipantJoined, events.UtteranceFinal, events.UtteranceFinal, events.ImportCompleted}
	if len(evs) != len(wantTypes) {
		t.Fatalf("%d events, want %d: %v", len(evs), len(wantTypes), evs)
	}
	for i, ev := range evs {
		if ev.GetType() != wantTypes[i] || ev.GetId() != uint32(i+1) || ev.GetActorParticipantId() != "importer" {
			t.Errorf("event %d: %v", i+1, ev)
		}
	}
	if si := evs[0].GetSessionImported(); si.GetSource() != "Chat export, #design" || si.GetTitle() != "Design review" ||
		evs[0].GetCommandId() != p1.GetCommandId() {
		t.Errorf("session.imported: %v", evs[0])
	}
	if j := evs[1].GetParticipantJoined(); j.GetParticipantId() != "imported:ada" || j.GetDisplayName() != "Ada" ||
		j.GetKind() != pHuman || !j.GetImported() || j.GetCaptured() {
		t.Errorf("imported participant: %v", evs[1])
	}
	if j := evs[2].GetParticipantJoined(); j.GetParticipantId() != "imported:claude" || j.GetKind() != pAgent {
		t.Errorf("imported agent: %v", evs[2])
	}
	u := evs[3].GetUtteranceFinal()
	if u.GetParticipantId() != "imported:ada" || u.GetText() != "Shall we ship the import?" || u.GetModality() != mVoice ||
		!u.GetOriginalTime().AsTime().Equal(spoken) || u.GetTranscribedAt() != nil {
		t.Errorf("imported utterance: %v", evs[3])
	}
	if evs[4].GetUtteranceFinal().GetOriginalTime() != nil {
		t.Errorf("an utterance without time got one: %v", evs[4])
	}
	if c := evs[8].GetImportCompleted(); c.GetUtterances() != 4 {
		t.Errorf("import.completed: %v", evs[8])
	}

	// Signed tree heads: the one of the last page covers the whole log.
	key := hubKey(t, im.a.Commands)
	if err := merkle.VerifyEvents(evs, r3.GetTreeHead(), key); err != nil {
		t.Fatalf("tree head of the last page: %v", err)
	}
	if err := merkle.VerifyEvents(evs[:5], again.GetTreeHead(), key); err != nil {
		t.Fatalf("tree head of the repeated first page: %v", err)
	}
	// The stream delivers the same log.
	c := follow(t, im.a, im.sid, len(evs))
	if err := merkle.VerifyEvents(c.events, c.head, key); err != nil || c.head.GetTreeSize() != 9 {
		t.Fatalf("stream: %v (head %v)", err, c.head)
	}
	// The end of the import starts a write to the archive, long before the interval.
	a := contracttest.WaitArchived(t, srv.SessionLogsDir(), im.sid, patience, func(a *contracttest.ArchivedSession) bool {
		return len(a.Events) == len(evs)
	})
	a.Verify(t, im.sid, key)
	if a.Events[0].GetSessionImported().GetSource() != "Chat export, #design" {
		t.Errorf("archived session is not marked as imported: %v", a.Events[0])
	}
}

// TestImportThenDeriveRecords: after the import, the session takes session commands like any
// other. A participant joins, writes the minutes and ends the session; the hub stores the minutes.
// Decisions refer to the imported session.
func TestImportThenDeriveRecords(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	im := newImporter(t, srv, "scribe")
	im.ok(&sessionimportv1.ImportConversationRequest{Conversation: conversation(), Participants: people(),
		Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "We ship on Friday."), utt("claude", "I will write the notes.")},
		Complete:   true})
	ctx := testCtx(t)
	s := im.a.Commands
	if _, err := s.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatalf("join an imported session: %v", err)
	}
	if _, err := s.UpdateMinutes(ctx, &sessioncommandsv1.UpdateMinutesRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "scribe", Text: "# Design review\n\n- Ship on Friday."}); err != nil {
		t.Fatal(err)
	}
	if _, err := im.a.Decision.RecordDecision(ctx, &decisionv1.RecordDecisionRequest{CommandId: coreapi.NewCommandID(),
		Text: "We ship on Friday.", AuthorParticipantId: "scribe", SessionId: im.sid}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EndSession(ctx, &sessioncommandsv1.EndSessionRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "scribe"}); err != nil {
		t.Fatal(err)
	}
	m, err := im.a.Minutes.GetMinutes(ctx, &minutesv1.GetMinutesRequest{SessionId: im.sid})
	if err != nil || m.GetMinutes().GetText() != "# Design review\n\n- Ship on Friday." {
		t.Fatalf("minutes of the imported session: %v, %v", m, err)
	}
	ds, err := im.a.Decision.ListDecisions(ctx, &decisionv1.ListDecisionsRequest{SessionId: im.sid})
	if err != nil || len(ds.GetDecisions()) != 1 {
		t.Fatalf("decisions of the imported session: %v, %v", ds, err)
	}
}

// TestImportKeepsOriginalTime: the session list returns the original period of an imported
// conversation, and a note, a decision and the minutes of the session carry original_time: the
// latest original time of the import when the hub wrote the record. A changed record keeps its
// original time, and a record that an older hub wrote gets the field with its next change. The
// author of a note may say when its statement was made, inside the original period of the session. A session that is not imported has no original period, and its records have
// no original_time.
func TestImportKeepsOriginalTime(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	im := newImporter(t, srv, "scribe")
	at := func(day int) *timestamppb.Timestamp {
		return timestamppb.New(time.Date(2020, 3, day, 9, 0, 0, 0, time.UTC))
	}
	said := func(speaker, text string, day int) *sessionimportv1.ImportedUtterance {
		u := utt(speaker, text)
		u.Time = at(day)
		return u
	}
	first := []*sessionimportv1.ImportedUtterance{said("ada", "We ship on Friday.", 2), said("claude", "I will write the notes.", 4),
		utt("ada", "This one has no time.")}
	im.ok(&sessionimportv1.ImportConversationRequest{Conversation: conversation(), Participants: people(), Utterances: first, Complete: true})
	ctx := testCtx(t)
	period := func() (from, to *timestamppb.Timestamp) {
		t.Helper()
		res, err := im.a.Sessions.ListSessions(ctx, &sessionlistv1.ListSessionsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range res.GetSessions() {
			if s.GetSessionId() == im.sid {
				return s.GetOriginalStartedAt(), s.GetOriginalEndedAt()
			}
		}
		t.Fatalf("the list does not have session %s", im.sid)
		return nil, nil
	}
	same := func(what string, got, want *timestamppb.Timestamp) {
		t.Helper()
		if got == nil || !got.AsTime().Equal(want.AsTime()) {
			t.Fatalf("%s: got %v, want %v", what, got.AsTime(), want.AsTime())
		}
	}
	from, to := period()
	same("original start of the session", from, at(2))
	same("original end of the session", to, at(4))

	note, err := im.a.Note.AddNote(ctx, &notev1.AddNoteRequest{CommandId: coreapi.NewCommandID(), Text: "The team ships on Fridays.",
		AuthorParticipantId: "scribe", SessionId: im.sid})
	if err != nil {
		t.Fatal(err)
	}
	same("original_time of the note", note.GetNote().GetOriginalTime(), at(4))
	dec, err := im.a.Decision.RecordDecision(ctx, &decisionv1.RecordDecisionRequest{CommandId: coreapi.NewCommandID(),
		Text: "We ship on Friday.", AuthorParticipantId: "scribe", SessionId: im.sid})
	if err != nil {
		t.Fatal(err)
	}
	same("original_time of the decision", dec.GetDecision().GetOriginalTime(), at(4))

	// The importer extends the conversation: the period grows, and a change takes the new end.
	im.ok(&sessionimportv1.ImportConversationRequest{Base: baseOf(first...), Participants: people(),
		Utterances: []*sessionimportv1.ImportedUtterance{said("ada", "It worked.", 9)}})
	if _, to = period(); true {
		same("original end after the extension", to, at(9))
	}
	// A change without original_time keeps the one that the note has.
	changed, err := im.a.Note.ChangeNote(ctx, &notev1.ChangeNoteRequest{CommandId: coreapi.NewCommandID(), Id: note.GetNote().GetId(),
		SessionId: im.sid, Text: "The team ships on Fridays.", AuthorParticipantId: "scribe"})
	if err != nil {
		t.Fatal(err)
	}
	same("original_time of the changed note", changed.GetNote().GetOriginalTime(), at(4))
	// The author says when the statement was made: on a change and on a new note.
	changed, err = im.a.Note.ChangeNote(ctx, &notev1.ChangeNoteRequest{CommandId: coreapi.NewCommandID(), Id: note.GetNote().GetId(),
		SessionId: im.sid, Text: "The team ships on Fridays.", AuthorParticipantId: "scribe", OriginalTime: at(2)})
	if err != nil {
		t.Fatal(err)
	}
	same("original_time that the author gave on a change", changed.GetNote().GetOriginalTime(), at(2))
	dated, err := im.a.Note.AddNote(ctx, &notev1.AddNoteRequest{CommandId: coreapi.NewCommandID(), Text: "The release worked.",
		AuthorParticipantId: "scribe", SessionId: im.sid, OriginalTime: at(5)})
	if err != nil {
		t.Fatal(err)
	}
	same("original_time that the author gave on a new note", dated.GetNote().GetOriginalTime(), at(5))
	// A time outside the original period of the session is refused, before and after it.
	for _, day := range []int{1, 10} {
		if _, err := im.a.Note.AddNote(ctx, &notev1.AddNoteRequest{CommandId: coreapi.NewCommandID(), Text: "Out of the period.",
			AuthorParticipantId: "scribe", SessionId: im.sid, OriginalTime: at(day)}); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("a new note with day %d: want invalid_argument, got %v", day, err)
		}
		if _, err := im.a.Note.ChangeNote(ctx, &notev1.ChangeNoteRequest{CommandId: coreapi.NewCommandID(), Id: note.GetNote().GetId(),
			SessionId: im.sid, Text: "x", AuthorParticipantId: "scribe", OriginalTime: at(day)}); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("a change with day %d: want invalid_argument, got %v", day, err)
		}
	}

	// A list returns the stored note with the field.
	notes, err := im.a.Note.ListNotes(ctx, &notev1.ListNotesRequest{SessionId: im.sid})
	if err != nil || len(notes.GetNotes()) != 2 {
		t.Fatalf("notes of the session: %v, %v", notes, err)
	}
	same("original_time of the first listed note", notes.GetNotes()[0].GetOriginalTime(), at(2))
	same("original_time of the second listed note", notes.GetNotes()[1].GetOriginalTime(), at(5))

	s := im.a.Commands
	if _, err := s.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateMinutes(ctx, &sessioncommandsv1.UpdateMinutesRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "scribe", Text: "# Design review"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EndSession(ctx, &sessioncommandsv1.EndSessionRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "scribe"}); err != nil {
		t.Fatal(err)
	}
	m, err := im.a.Minutes.GetMinutes(ctx, &minutesv1.GetMinutesRequest{SessionId: im.sid})
	if err != nil {
		t.Fatal(err)
	}
	same("original_time of the minutes", m.GetMinutes().GetOriginalTime(), at(9))

	// A live session has no original time.
	live := srv.Participant(t, "ada", "Ada", human)
	lsid := coreapi.NewCommandID()
	if _, err := live.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: lsid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatal(err)
	}
	ln, err := live.Note.AddNote(ctx, &notev1.AddNoteRequest{CommandId: coreapi.NewCommandID(), Text: "A live note.",
		AuthorParticipantId: "ada", SessionId: lsid})
	if err != nil || ln.GetNote().GetOriginalTime() != nil {
		t.Fatalf("note of a live session: %v, %v", ln, err)
	}
	for _, sid := range []string{lsid, ""} {
		if _, err := live.Note.AddNote(ctx, &notev1.AddNoteRequest{CommandId: coreapi.NewCommandID(), Text: "A dated live note.",
			AuthorParticipantId: "ada", SessionId: sid, OriginalTime: at(3)}); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("original_time without an imported session (%q): want invalid_argument, got %v", sid, err)
		}
	}
	res, err := live.Sessions.ListSessions(ctx, &sessionlistv1.ListSessionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range res.GetSessions() {
		if s.GetSessionId() == lsid && (s.GetOriginalStartedAt() != nil || s.GetOriginalEndedAt() != nil) {
			t.Fatalf("a live session has an original period: %v", s)
		}
	}
}

// TestImportTitleInList: the session list returns the title of an imported conversation, so a
// reader can tell the sessions apart. A session that is not imported has no title.
func TestImportTitleInList(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	im := newImporter(t, srv, "scribe")
	im.ok(&sessionimportv1.ImportConversationRequest{Conversation: conversation(), Participants: people(),
		Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "We ship on Friday.")}, Complete: true})
	res, err := im.a.Sessions.ListSessions(testCtx(t), &sessionlistv1.ListSessionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range res.GetSessions() {
		switch {
		case s.GetSessionId() == im.sid:
			found = true
			if s.GetTitle() != "Design review" {
				t.Fatalf("title of the imported session: got %q, want %q", s.GetTitle(), "Design review")
			}
		case !s.GetImported() && s.GetTitle() != "":
			t.Fatalf("a session that is not imported has a title: %v", s)
		}
	}
	if !found {
		t.Fatalf("the list does not have session %s", im.sid)
	}
}

// TestImportRules: what a page must contain, and when the hub rejects it.
func TestImportRules(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	im := newImporter(t, srv, "importer")
	other := srv.Participant(t, "other", "Other", human)
	first := func() *sessionimportv1.ImportConversationRequest {
		return &sessionimportv1.ImportConversationRequest{Conversation: conversation(), Participants: people(),
			Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "Hello.")}}
	}
	bad := map[string]func(r *sessionimportv1.ImportConversationRequest){
		"no conversation": func(r *sessionimportv1.ImportConversationRequest) { r.Conversation = nil },
		"no source":       func(r *sessionimportv1.ImportConversationRequest) { r.Conversation.Source = " " },
		"bad key":         func(r *sessionimportv1.ImportConversationRequest) { r.Participants[0].Key = "a:b" },
		"repeated key":    func(r *sessionimportv1.ImportConversationRequest) { r.Participants[1].Key = "ada" },
		"no name":         func(r *sessionimportv1.ImportConversationRequest) { r.Participants[0].DisplayName = "" },
		"no kind":         func(r *sessionimportv1.ImportConversationRequest) { r.Participants[0].Kind = 0 },
		"unknown speaker": func(r *sessionimportv1.ImportConversationRequest) { r.Utterances[0].Speaker = "nobody" },
		"no text":         func(r *sessionimportv1.ImportConversationRequest) { r.Utterances[0].Text = " " },
		"no modality":     func(r *sessionimportv1.ImportConversationRequest) { r.Utterances[0].Modality = 0 },
		"too many utterances": func(r *sessionimportv1.ImportConversationRequest) {
			r.Utterances = make([]*sessionimportv1.ImportedUtterance, 1001)
		},
	}
	for name, change := range bad {
		r := first()
		change(r)
		if _, err := im.page(r); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: want invalid_argument, got %v", name, err)
		}
	}
	if _, err := im.a.Import.ImportConversation(testCtx(t), &sessionimportv1.ImportConversationRequest{CommandId: coreapi.NewCommandID(),
		ParticipantId: "importer", Conversation: conversation()}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("no session: want invalid_argument, got %v", err)
	}
	if evs := im.events(); len(evs) != 0 {
		t.Fatalf("rejected pages stored events: %v", evs)
	}
	// Only the participant of the token imports.
	r := first()
	r.ParticipantId = "other"
	im.fails(connect.CodePermissionDenied, r)

	start := first()
	start.CommandId = coreapi.NewCommandID()
	im.ok(start)
	ctx := testCtx(t)
	// While the import runs, the session takes no session commands, and no pages of others.
	if _, err := other.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID()}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("join during the import: want failed_precondition, got %v", err)
	}
	if _, err := other.Import.ImportConversation(ctx, &sessionimportv1.ImportConversationRequest{SessionId: im.sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: "other", Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "Mine.")}}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("page of another participant: want permission_denied, got %v", err)
	}
	// A later page starts no new import, adds no known speaker again, and is not empty.
	again := first()
	again.Participants = nil
	im.fails(connect.CodeFailedPrecondition, again)
	im.fails(connect.CodeInvalidArgument, &sessionimportv1.ImportConversationRequest{
		Participants: []*sessionimportv1.ImportedParticipant{{Key: "ada", DisplayName: "Ada", Kind: pHuman}}})
	im.fails(connect.CodeInvalidArgument, &sessionimportv1.ImportConversationRequest{})
	// The command ID of a page is not a session command.
	if _, err := im.a.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: im.sid, CommandId: start.GetCommandId()}); connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Errorf("join with the command ID of a page: want already_exists, got %v", err)
	}
	done := im.ok(&sessionimportv1.ImportConversationRequest{Complete: true})
	// After the import: no more pages; session commands work.
	im.fails(connect.CodeFailedPrecondition, &sessionimportv1.ImportConversationRequest{Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "Late.")}})
	if _, err := other.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Errorf("join after the import: %v", err)
	}
	// Nobody can mark an imported sentence off the record: its speaker has no key (#50).
	if _, err := im.a.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatal(err)
	}
	if _, err := im.a.Commands.MarkOffTheRecord(ctx, &sessioncommandsv1.MarkOffTheRecordRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "importer", UtteranceEventId: done.GetFirstEventId() - 1}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("mark an imported sentence off the record: want permission_denied, got %v", err)
	}

	// A session with live events cannot be imported into.
	live := newImporter(t, srv, "live")
	if _, err := live.a.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: live.sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatal(err)
	}
	live.fails(connect.CodeFailedPrecondition, first())
	live.fails(connect.CodeFailedPrecondition, &sessionimportv1.ImportConversationRequest{Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "Hi.")}})

	// A stage link cannot import.
	link, err := im.a.Identity.CreateStageLink(ctx, &identityv1.CreateStageLinkRequest{ReadOnly: true, SessionId: im.sid, CommandId: coreapi.NewCommandID()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = srv.WithToken(t, stageToken(t, link.GetUrl())).Import.ImportConversation(ctx, &sessionimportv1.ImportConversationRequest{SessionId: "x",
		CommandId: coreapi.NewCommandID(), ParticipantId: "importer", Conversation: conversation()})
	if code := connect.CodeOf(err); code != connect.CodePermissionDenied {
		t.Errorf("import with a stage link: want permission_denied, got %v", err)
	}
	// Without a token nothing is imported.
	if _, err := srv.Anonymous(t).Import.ImportConversation(ctx, &sessionimportv1.ImportConversationRequest{SessionId: "x",
		CommandId: coreapi.NewCommandID(), ParticipantId: "importer", Conversation: conversation()}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("import without a token: want unauthenticated, got %v", err)
	}
}

// TestImportSurvivesRestart: an import that is not complete is restored from the archive after a
// clean stop of the hub, and continues with its next page.
func TestImportSurvivesRestart(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil, "-archive-interval", "1h")
	im := newImporter(t, srv, "importer")
	im.ok(&sessionimportv1.ImportConversationRequest{Conversation: conversation(), Participants: people(),
		Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "Before the restart.")}})
	if code, err := srv.Stop(10 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop the hub: exit %d, %v", code, err)
	}
	srv2 := contracttest.StartHubIn(t, srv.DataDir, srv.AdminKey, nil, "-archive-interval", "1h")
	im.a = srv2.WithKey(t, im.a.Key)
	if _, err := im.a.Commands.Join(testCtx(t), &sessioncommandsv1.JoinRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID()}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("join a restored import that is not complete: want failed_precondition, got %v", err)
	}
	res := im.ok(&sessionimportv1.ImportConversationRequest{Utterances: []*sessionimportv1.ImportedUtterance{utt("claude", "After it.")},
		Complete: true})
	if res.GetFirstEventId() != 5 || res.GetLastEventId() != 6 || !res.GetComplete() {
		t.Fatalf("page after the restart: %v", res)
	}
	evs := im.events()
	if err := merkle.VerifyEvents(evs, res.GetTreeHead(), hubKey(t, im.a.Commands)); err != nil {
		t.Fatal(err)
	}
	if evs[0].GetType() != events.SessionImported || evs[5].GetImportCompleted().GetUtterances() != 2 {
		t.Fatalf("restored import: %v", evs)
	}
}

// TestStageShowsImportedSession (risk-imported-conversation, #52): the stage of an imported session
// says where the conversation comes from and who imported it, and never calls it live. Imported
// speakers are marked "imported", and imported contributions show their original time. Before the
// import is complete, the stage says so.
func TestStageShowsImportedSession(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	im := newImporter(t, srv, "ada")
	said := time.Date(2026, 11, 2, 9, 30, 0, 0, time.UTC)
	im.ok(&sessionimportv1.ImportConversationRequest{
		Conversation: &sessionimportv1.Conversation{Source: "Chat export, #planning", Title: "Release planning"},
		Participants: []*sessionimportv1.ImportedParticipant{{Key: "kim", DisplayName: "Kim", Kind: pHuman}},
		Utterances:   []*sessionimportv1.ImportedUtterance{{Speaker: "kim", Text: "We release on Monday.", Modality: mText, Time: timestamppb.New(said)}},
	})
	st := openStage(t, srv, stageLink(t, im.a, im.sid))

	importing := func(n *html.Node) bool { return len(findAll(n, withAttr("data-imported", "importing"))) == 1 }
	o := st.wait("origin", "an import that is not complete", importing)
	for _, want := range []string{"Chat export, #planning", "Release planning", "ada", "not complete", "not who said what"} {
		if !strings.Contains(text(o), want) {
			t.Errorf("origin %q does not contain %q", text(o), want)
		}
	}
	st.wait("status", "imported status", hasStatus("imported"))
	p := st.wait("participants", "Kim", func(n *html.Node) bool { return participantEl(n, "imported:kim") != nil })
	if el := participantEl(p, "imported:kim"); attrOf(el, "data-capture") != "imported" || !strings.Contains(text(el), "imported") {
		t.Errorf("imported participant: %s", text(el))
	}
	u := st.wait("utterances", "the imported contribution", func(n *html.Node) bool { return len(findAll(n, byTag("time"))) == 1 })
	if tm := findAll(u, byTag("time"))[0]; attrOf(tm, "datetime") != "2026-11-02T09:30:00Z" || text(tm) != "2026-11-02 09:30 UTC" {
		t.Errorf("original time: %q %q", attrOf(tm, "datetime"), text(tm))
	}

	im.ok(&sessionimportv1.ImportConversationRequest{Complete: true})
	o = st.wait("origin", "a complete import", func(n *html.Node) bool { return len(findAll(n, withAttr("data-imported", "complete"))) == 1 })
	if strings.Contains(text(o), "not complete") {
		t.Errorf("origin of a complete import: %q", text(o))
	}
	// A participant who joins live is not marked imported; their contributions have no original time.
	if _, err := im.a.Commands.Join(testCtx(t), &sessioncommandsv1.JoinRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID(), Kind: pAgent}); err != nil {
		t.Fatal(err)
	}
	p = st.wait("participants", "ada joined", func(n *html.Node) bool { return participantEl(n, "ada") != nil })
	if attrOf(participantEl(p, "ada"), "data-capture") != "not-captured" {
		t.Errorf("live participant: %s", text(participantEl(p, "ada")))
	}
	st.wait("status", "imported status after the import", hasStatus("imported"))

	// A live session has no origin line.
	m := newStageMeetingOn(t, srv)
	live := openStage(t, srv, m.link)
	live.wait("status", "live status", hasStatus("live"))
	if o := live.wait("origin", "the origin region", func(*html.Node) bool { return true }); text(o) != "" {
		t.Errorf("origin of a live session: %q", text(o))
	}
}

func attrOf(n *html.Node, key string) string {
	v, _ := attr(n, key)
	return v
}

// baseOf returns the base of a page that builds on the utterances us.
func baseOf(us ...*sessionimportv1.ImportedUtterance) *sessionimportv1.ImportBase {
	var d []byte
	for _, u := range us {
		d = sessionimportv1.ImportDigest(d, u)
	}
	return &sessionimportv1.ImportBase{Utterances: uint32(len(us)), Digest: d}
}

// TestImportExtend: the importer extends a complete import with a page whose base names the
// imported utterances. The hub takes it only if the count and the digest match; the new
// participants and utterances follow the last event, and import.completed carries the new total.
// A participant of the import may come again if it is the same. The base is refused for a
// conversation that changed, for another participant, for a session that is not imported, and
// after the session ended.
func TestImportExtend(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	im := newImporter(t, srv, "importer")
	other := srv.Participant(t, "other", "Other", human)
	ctx := testCtx(t)
	hello, reply := utt("ada", "Hello."), utt("claude", "Hi, Ada.")
	hello.Time = timestamppb.New(time.Date(2026, 11, 20, 16, 0, 0, 0, time.UTC))
	im.ok(&sessionimportv1.ImportConversationRequest{Conversation: conversation(), Participants: people(),
		Utterances: []*sessionimportv1.ImportedUtterance{hello, reply}, Complete: true})
	// The session goes on like any other: someone joins (event 7).
	if _, err := other.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatal(err)
	}

	// A page without a base is still refused after the import.
	im.fails(connect.CodeFailedPrecondition, &sessionimportv1.ImportConversationRequest{Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "Late.")}})
	// A base that does not match: another count, another text, another time.
	changed := utt("ada", "Hello!")
	changed.Time = hello.Time
	moved := utt("ada", "Hello.")
	for name, b := range map[string]*sessionimportv1.ImportBase{
		"fewer utterances": baseOf(hello),
		"changed text":     baseOf(changed, reply),
		"changed time":     baseOf(moved, reply),
		"no digest":        {Utterances: 2},
	} {
		if _, err := im.page(&sessionimportv1.ImportConversationRequest{Base: b, Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "Next.")}}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("%s: want failed_precondition, got %v", name, err)
		}
	}
	// A base with a conversation, an empty page, a known speaker with another name.
	im.fails(connect.CodeInvalidArgument, &sessionimportv1.ImportConversationRequest{Base: baseOf(hello, reply), Conversation: conversation(),
		Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "Next.")}})
	im.fails(connect.CodeInvalidArgument, &sessionimportv1.ImportConversationRequest{Base: baseOf(hello, reply)})
	im.fails(connect.CodeInvalidArgument, &sessionimportv1.ImportConversationRequest{Base: baseOf(hello, reply),
		Participants: []*sessionimportv1.ImportedParticipant{{Key: "ada", DisplayName: "Ada Lovelace", Kind: pHuman}}})
	// Only the importer extends the session.
	if _, err := other.Import.ImportConversation(ctx, &sessionimportv1.ImportConversationRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "other", Base: baseOf(hello, reply), Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "Mine.")}}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("base of another participant: want permission_denied, got %v", err)
	}
	if n := len(im.events()); n != 7 {
		t.Fatalf("refused pages stored events: %d events", n)
	}

	// The matching base: ada again (the same), a new speaker, two utterances, complete.
	bob := &sessionimportv1.ImportedParticipant{Key: "bob", DisplayName: "Bob", Kind: pHuman}
	next := &sessionimportv1.ImportConversationRequest{CommandId: coreapi.NewCommandID(), Base: baseOf(hello, reply),
		Participants: []*sessionimportv1.ImportedParticipant{people()[0], bob},
		Utterances:   []*sessionimportv1.ImportedUtterance{utt("bob", "I am late."), utt("ada", "Welcome, Bob.")}, Complete: true}
	res := im.ok(next)
	if res.GetFirstEventId() != 8 || res.GetLastEventId() != 11 || !res.GetComplete() {
		t.Fatalf("extension: %v", res)
	}
	evs := im.events()
	if len(evs) != 11 || evs[7].GetParticipantJoined().GetParticipantId() != "imported:bob" ||
		evs[8].GetUtteranceFinal().GetParticipantId() != "imported:bob" || evs[9].GetUtteranceFinal().GetText() != "Welcome, Bob." ||
		evs[10].GetImportCompleted().GetUtterances() != 4 {
		t.Fatalf("events of the extension: %v", evs[7:])
	}
	for _, ev := range evs[7:] {
		if ev.GetCommandId() != next.GetCommandId() || ev.GetActorParticipantId() != "importer" {
			t.Errorf("event %d: command %q, actor %q", ev.GetId(), ev.GetCommandId(), ev.GetActorParticipantId())
		}
	}
	// The same page again stores nothing new; the old base no longer matches.
	if again := im.ok(next); !again.GetDuplicate() || again.GetLastEventId() != 11 {
		t.Errorf("repeated page: %v", again)
	}
	next.CommandId = coreapi.NewCommandID()
	im.fails(connect.CodeFailedPrecondition, next)
	// The new base covers all four utterances, in the order of the log.
	all := []*sessionimportv1.ImportedUtterance{hello, reply, utt("bob", "I am late."), utt("ada", "Welcome, Bob.")}
	im.ok(&sessionimportv1.ImportConversationRequest{Base: baseOf(all...), Utterances: []*sessionimportv1.ImportedUtterance{utt("bob", "Thanks.")}})

	// After the end of the session, no base matches any more.
	all = append(all, utt("bob", "Thanks."))
	if _, err := other.Commands.EndSession(ctx, &sessioncommandsv1.EndSessionRequest{SessionId: im.sid, CommandId: coreapi.NewCommandID(), ParticipantId: "other"}); err != nil {
		t.Fatal(err)
	}
	im.fails(connect.CodeFailedPrecondition, &sessionimportv1.ImportConversationRequest{Base: baseOf(all...),
		Utterances: []*sessionimportv1.ImportedUtterance{utt("ada", "After the end.")}})

	// A live session has no import to extend.
	live := newImporter(t, srv, "live")
	if _, err := live.a.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: live.sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatal(err)
	}
	live.fails(connect.CodeFailedPrecondition, &sessionimportv1.ImportConversationRequest{Base: baseOf(), Participants: people()})
}

// TestImportContinue: an import that stopped halfway continues with a page whose base names the
// utterances that arrived, and completes (#51).
func TestImportContinue(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	im := newImporter(t, srv, "importer")
	hello := utt("ada", "Hello.")
	im.ok(&sessionimportv1.ImportConversationRequest{Conversation: conversation(), Participants: people(),
		Utterances: []*sessionimportv1.ImportedUtterance{hello}})
	res := im.ok(&sessionimportv1.ImportConversationRequest{Base: baseOf(hello),
		Utterances: []*sessionimportv1.ImportedUtterance{utt("claude", "Hi.")}, Complete: true})
	evs := im.events()
	if !res.GetComplete() || len(evs) != 6 || evs[5].GetImportCompleted().GetUtterances() != 2 {
		t.Fatalf("continued import: %v, %v", res, evs)
	}
}
