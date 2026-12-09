package contract

// Contract tests of the ingest state (dec-ingest-state) through if-ingest-api, the ingest queue of
// the wiki (if-wiki-api) and the Git access (if-git-access), against the real office-hub.

import (
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	recordscheck "github.com/mrsimpson/agentic-office/hub/records/check"
	ingestv1 "github.com/mrsimpson/agentic-office/hub/records/ingest/api"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// setIngested sets the ingested date of a session or a source as a; a zero until clears it.
func setIngested(t *testing.T, a *contracttest.Actor, session, source string, until time.Time) (*ingestv1.SetIngestedDateResponse, error) {
	t.Helper()
	req := &ingestv1.SetIngestedDateRequest{SessionId: session, Source: source, AuthorParticipantId: a.ParticipantID}
	if !until.IsZero() {
		req.IngestedUntil = timestamppb.New(until)
	}
	return a.Ingest.SetIngestedDate(testCtx(t), req)
}

// ingestedOf returns the ingested date of a session or a source as a reads it; zero means none.
func ingestedOf(t *testing.T, a *contracttest.Actor, session, source string) time.Time {
	t.Helper()
	res, err := a.Ingest.GetIngestState(testCtx(t), &ingestv1.GetIngestStateRequest{SessionId: session, Source: source})
	if err != nil {
		t.Fatalf("the ingest state of %q%q: %v", session, source, err)
	}
	if res.GetState().GetIngestedUntil() == nil {
		return time.Time{}
	}
	return res.GetState().GetIngestedUntil().AsTime()
}

// queuedOf returns the paths of the queue that are among paths, in the order of the queue.
func queuedOf(t *testing.T, a *contracttest.Actor, paths ...string) []string {
	t.Helper()
	var out []string
	for _, p := range wikiQueue(t, a) {
		if slices.Contains(paths, p) {
			out = append(out, p)
		}
	}
	return out
}

// TestIngestState: the ingested date of a released session decides which of its sources are in
// the ingest queue; citations do not. Any participant of the tenant may set, change or clear it.
// A session that is not released has none, and gets the same answer as one that does not exist.
// A source without a session has its own date. No push may write the ingest state, and it is not
// in the index or the search.
func TestIngestState(t *testing.T) {
	t.Parallel()
	m := newMeetingArgs(t, "-release-grace-period", "1h")
	ada := m.join("Ada", kHuman)
	carl := m.register("Carl", kHuman).ParticipantID
	bot := m.register("Bot", kAgent).ParticipantID
	n1 := m.note(ada, m.sid, "We hire two people in spring.")
	n1Path := recordscheck.FilePath(recordscheck.SchemaNote, n1.GetId())

	// Before the release: the same answer as for a session that does not exist.
	_, err := setIngested(t, m.a(ada), m.sid, "", time.Now())
	wantCode(t, "the ingested date of a session that is not released", err, connect.CodeFailedPrecondition)
	_, err2 := setIngested(t, m.a(ada), "s-does-not-exist", "", time.Now())
	wantCode(t, "the ingested date of a session that does not exist", err2, connect.CodeFailedPrecondition)
	if err != nil && err2 != nil && connect.CodeOf(err) == connect.CodeFailedPrecondition && err.Error() != err2.Error() {
		t.Errorf("the answers differ:\n %v\n %v", err, err2)
	}

	m.end(ada)
	if _, err := m.releaseBy(ada); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the released note in the queue", func() bool {
		return slices.Equal(queuedOf(t, m.a(carl), n1Path), []string{n1Path})
	})
	if got := ingestedOf(t, m.a(carl), m.sid, ""); !got.IsZero() {
		t.Errorf("a new session has the ingested date %v", got)
	}

	// A member who did not take part sets the date: the sources of the session leave the queue.
	until := time.Now().UTC()
	res, err := setIngested(t, m.a(carl), m.sid, "", until)
	if err != nil || res.GetUnchanged() || res.GetState().GetSessionId() != m.sid || !res.GetState().GetIngestedUntil().AsTime().Equal(until) {
		t.Fatalf("set the ingested date: %v, %v", res, err)
	}
	waitFor(t, "the ingested note out of the queue", func() bool { return len(queuedOf(t, m.a(ada), n1Path)) == 0 })
	if got := ingestedOf(t, m.a(ada), m.sid, ""); !got.Equal(until) {
		t.Errorf("the ingested date %v, want %v", got, until)
	}
	art := wikiArtifact(t, m.a(ada), n1Path)
	if art.GetQueued() || !art.GetIngestedUntil().AsTime().Equal(until) {
		t.Errorf("the note in the wiki: queued %v, ingested until %v", art.GetQueued(), art.GetIngestedUntil())
	}
	if again, err := setIngested(t, m.a(ada), m.sid, "", until); err != nil || !again.GetUnchanged() {
		t.Errorf("set the same date again: %v, %v", again, err)
	}
	p := recordscheck.IngestSessionPath(m.sid)
	if c := commitsAt(t, m.srv, p); len(c) != 1 || !strings.HasPrefix(c[0], "Carl|") {
		t.Errorf("the commits of %s: %v", p, c)
	}

	// A note of the session written after the date is in the queue again.
	late := m.note(ada, m.sid, "We also hire a designer.")
	latePath := recordscheck.FilePath(recordscheck.SchemaNote, late.GetId())
	waitFor(t, "the late note in the queue", func() bool {
		return slices.Equal(queuedOf(t, m.a(ada), n1Path, latePath), []string{latePath})
	})
	if !wikiArtifact(t, m.a(ada), latePath).GetQueued() {
		t.Errorf("the late note is not queued")
	}

	// A team agent clears the date: all sources of the session are back.
	if res, err := setIngested(t, m.a(bot), m.sid, "", time.Time{}); err != nil || res.GetState().GetIngestedUntil() != nil {
		t.Fatalf("clear the ingested date: %v, %v", res, err)
	}
	waitFor(t, "the sources back in the queue", func() bool {
		return slices.Equal(queuedOf(t, m.a(ada), n1Path, latePath), []string{n1Path, latePath})
	})
	if got := ingestedOf(t, m.a(ada), m.sid, ""); !got.IsZero() {
		t.Errorf("the cleared date reads %v", got)
	}
	if got := m.artifact(p); got != "" {
		t.Errorf("a cleared date still has its file:\n%s", got)
	}

	// A source without a session has its own date; a source of a session has none.
	free := m.note(ada, "", "Ask the bank about the loan.")
	freePath := recordscheck.FilePath(recordscheck.SchemaNote, free.GetId())
	waitFor(t, "the free note in the queue", func() bool { return len(queuedOf(t, m.a(ada), freePath)) == 1 })
	if _, err := setIngested(t, m.a(ada), "", freePath, time.Now()); err != nil {
		t.Fatalf("set the ingested date of a source: %v", err)
	}
	waitFor(t, "the free note out of the queue", func() bool { return len(queuedOf(t, m.a(ada), freePath)) == 0 })
	if got := ingestedOf(t, m.a(carl), "", freePath); got.IsZero() {
		t.Errorf("the source has no ingested date")
	}
	_, err = setIngested(t, m.a(ada), "", n1Path, time.Now())
	wantCode(t, "the ingested date of a source of a session", err, connect.CodeInvalidArgument)
	_, err = setIngested(t, m.a(ada), "", "notes/000099.md", time.Now())
	wantCode(t, "the ingested date of a source that does not exist", err, connect.CodeFailedPrecondition)

	// Refused requests.
	_, err = setIngested(t, m.a(ada), "", "documents/pricing.md", time.Now())
	wantCode(t, "a path that is no source", err, connect.CodeInvalidArgument)
	_, err = setIngested(t, m.a(ada), m.sid, freePath, time.Now())
	wantCode(t, "two targets", err, connect.CodeInvalidArgument)
	_, err = setIngested(t, m.a(ada), "", "", time.Now())
	wantCode(t, "no target", err, connect.CodeInvalidArgument)
	_, err = setIngested(t, m.a(ada), m.sid, "", time.Now().Add(time.Hour))
	wantCode(t, "a date in the future", err, connect.CodeInvalidArgument)
	_, err = m.a(ada).Ingest.SetIngestedDate(testCtx(t), &ingestv1.SetIngestedDateRequest{SessionId: m.sid,
		IngestedUntil: timestamppb.Now(), AuthorParticipantId: carl})
	wantCode(t, "another author than the caller", err, connect.CodePermissionDenied)

	// No push writes or removes an ingest state.
	if _, err := setIngested(t, m.a(ada), m.sid, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	pu := newPusher(t, m.srv, m.a(ada), "Ada", contracttest.DefaultTenant)
	refusedPush := func(what string) {
		t.Helper()
		out, code := pu.push()
		if code == 0 || !strings.Contains(out, "only the hub writes this file") {
			t.Errorf("a push that %s: %d\n%s", what, code, out)
		}
		pu.mustGit("reset", "-q", "--hard", "origin/main")
	}
	lateState := recordscheck.IngestSourcePath(latePath)
	pu.commitFile(lateState, string(recordscheck.MarshalIngest(recordscheck.IngestState{Source: latePath, Until: time.Now().UTC()})))
	refusedPush("writes an ingest state")
	pu.mustGit("rm", "-q", p)
	pu.mustGit("commit", "-q", "-m", "remove the ingest state")
	refusedPush("removes an ingest state")

	// The ingest state is not in the index or the search.
	for _, x := range wikiIndex(t, m.a(ada), "") {
		if strings.HasPrefix(x, recordscheck.IngestDir+"/") {
			t.Errorf("the index lists the ingest state %s", x)
		}
	}
	for _, x := range wikiSearch(t, m.a(ada), "ingested") {
		if strings.HasPrefix(x, recordscheck.IngestDir+"/") {
			t.Errorf("the search finds the ingest state %s", x)
		}
	}
}
