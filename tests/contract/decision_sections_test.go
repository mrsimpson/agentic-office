package contract

// Contract tests of the sections of a decision after Michael Nygard (if-decision-api,
// if-records-check, if-records-describe): title, context, consequences and supersedes are
// optional and additive, there is no stored status, and superseded_by is derived. They start the
// real office-hub and use the Connect clients, the check interface and the git command line tool.

import (
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	recordscheck "github.com/mrsimpson/agentic-office/hub/records/check"
	decisionv1 "github.com/mrsimpson/agentic-office/hub/records/decision/api"
	recordsdescribe "github.com/mrsimpson/agentic-office/hub/records/describe"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// recordFull records a decision with the given request fields as a, and returns the error.
func recordFull(t *testing.T, a *contracttest.Actor, mod func(*decisionv1.RecordDecisionRequest)) (*decisionv1.Decision, error) {
	t.Helper()
	req := &decisionv1.RecordDecisionRequest{CommandId: coreapi.NewCommandID(), Text: "We ship on Friday.", AuthorParticipantId: a.ParticipantID}
	mod(req)
	res, err := a.Decision.RecordDecision(testCtx(t), req)
	return res.GetDecision(), err
}

func mustRecordFull(t *testing.T, a *contracttest.Actor, mod func(*decisionv1.RecordDecisionRequest)) *decisionv1.Decision {
	t.Helper()
	d, err := recordFull(t, a, mod)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// A decision in the old form, with only its text, still records and lists, and its file has none of
// the new fields. A file as an old hub wrote it is valid and readable after a restart.
func TestDecisionOldFormStillWorks(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	d := recordDecision(t, ada, "We ship on Friday.", "")
	if d.GetTitle() != "" || d.GetContext() != "" || d.GetConsequences() != "" || len(d.GetSupersedes()) != 0 || len(d.GetSupersededBy()) != 0 {
		t.Fatalf("a decision without the new fields has them: %v", d)
	}
	raw := show(t, srv, "decisions/000001.yaml")
	for _, k := range []string{"title", "context", "consequences", "supersedes", "superseded_by", "status"} {
		if y := archivedYAML(t, srv, "decisions/000001.yaml"); y[k] != nil {
			t.Errorf("the file has the field %s:\n%s", k, raw)
		}
	}
	// What an old hub wrote: a file with the fields of the old contract only.
	if reasons := recordscheck.Validate("office.decision.v1", "decisions/000001.yaml", []byte(decisionFile)); len(reasons) != 0 {
		t.Fatalf("the check rejects an old decision file: %v", reasons)
	}
	stopAndCorrupt(t, srv, "decisions/000002.yaml", replace(t, decisionFile, "id: 1", "id: 2"))
	srv = contracttest.StartHubIn(t, srv.DataDir, srv.AdminKey, nil)
	ada = srv.WithKey(t, ada.Key)
	got := listDecisions(t, ada, &decisionv1.ListDecisionsRequest{})
	wantIDs(t, "after the restart", got, 1, 2)
	if got[1].GetText() != "Use Go for every component." || got[1].GetTitle() != "" {
		t.Errorf("old decision: %v", got[1])
	}
}

// The new fields round-trip through the interface and the file, and a text with line breaks in
// context is a literal block. Nothing like a status is stored.
func TestDecisionSectionsRoundTrip(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	old := recordDecision(t, ada, "We ship on Mondays.", "")
	d := mustRecordFull(t, ada, func(r *decisionv1.RecordDecisionRequest) {
		r.Title = "  Release day "
		r.Context = "Monday releases collided with the audit.\n\n- option A\n- option B"
		r.Consequences = "Hotfixes wait until Friday."
		r.Supersedes = []uint32{old.GetId()}
	})
	if d.GetId() != 2 || d.GetTitle() != "Release day" || !strings.HasPrefix(d.GetContext(), "Monday releases") ||
		d.GetConsequences() != "Hotfixes wait until Friday." || !slices.Equal(d.GetSupersedes(), []uint32{1}) {
		t.Fatalf("recorded: %v", d)
	}
	got := listDecisions(t, ada, &decisionv1.ListDecisionsRequest{})
	wantIDs(t, "list", got, 1, 2)
	if got[1].String() != d.String() {
		t.Fatalf("listed %v, recorded %v", got[1], d)
	}
	if !slices.Equal(got[0].GetSupersededBy(), []uint32{2}) {
		t.Fatalf("decision 1 is superseded by %v, want [2]", got[0].GetSupersededBy())
	}
	y := archivedYAML(t, srv, "decisions/000002.yaml")
	if y["title"] != "Release day" || y["consequences"] != "Hotfixes wait until Friday." || y["superseded_by"] != nil || y["status"] != nil {
		t.Fatalf("file: %v", y)
	}
	if s, _ := y["supersedes"].([]any); len(s) != 1 || s[0] != 1 {
		t.Fatalf("supersedes in the file: %v", y["supersedes"])
	}
	raw := show(t, srv, "decisions/000002.yaml")
	if !strings.Contains(raw, "context: |-\n    Monday releases") {
		t.Errorf("a context with line breaks is not a literal block:\n%s", raw)
	}
	if y := archivedYAML(t, srv, "decisions/000001.yaml"); y["superseded_by"] != nil {
		t.Errorf("superseded_by is stored in the file of decision 1: %v", y)
	}
	if reasons := recordscheck.Validate("office.decision.v1", "decisions/000002.yaml", []byte(raw)); len(reasons) != 0 {
		t.Fatalf("the check rejects the file of the hub: %v", reasons)
	}
	// A restart reads the files again; the derived field comes back.
	if code, err := srv.Stop(30 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: %d, %v", code, err)
	}
	srv = contracttest.StartHubIn(t, srv.DataDir, srv.AdminKey, nil)
	ada = srv.WithKey(t, ada.Key)
	got = listDecisions(t, ada, &decisionv1.ListDecisionsRequest{})
	if got[1].String() != d.String() || !slices.Equal(got[0].GetSupersededBy(), []uint32{2}) {
		t.Errorf("after the restart: %v", got)
	}
	// A repeated command returns the same decision; another title is AlreadyExists.
	req := &decisionv1.RecordDecisionRequest{CommandId: d.GetCommandId(), Text: d.GetText(), AuthorParticipantId: "ada", Title: "Release day",
		Context: d.GetContext(), Consequences: d.GetConsequences(), Supersedes: []uint32{1}}
	res, err := ada.Decision.RecordDecision(testCtx(t), req)
	if err != nil || !res.GetDuplicate() || res.GetDecision().GetId() != 2 {
		t.Fatalf("repeat: %v, %v", res, err)
	}
	req.Title = "Other"
	_, err = ada.Decision.RecordDecision(testCtx(t), req)
	wantCode(t, "same command, other title", err, connect.CodeAlreadyExists)
}

// The limits and the rules of supersedes.
func TestDecisionSectionsRules(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	joinAll(t, "s1", ada)
	recordDecision(t, ada, "First.", "")    // 1, released
	recordDecision(t, ada, "Staged.", "s1") // 2, staged
	cases := []struct {
		name string
		mod  func(*decisionv1.RecordDecisionRequest)
	}{
		{"title with a line break", func(r *decisionv1.RecordDecisionRequest) { r.Title = "a\nb" }},
		{"title too long", func(r *decisionv1.RecordDecisionRequest) { r.Title = strings.Repeat("x", 121) }},
		{"context too long", func(r *decisionv1.RecordDecisionRequest) { r.Context = strings.Repeat("x", 10001) }},
		{"consequences too long", func(r *decisionv1.RecordDecisionRequest) { r.Consequences = strings.Repeat("x", 10001) }},
		{"too many supersedes", func(r *decisionv1.RecordDecisionRequest) {
			for i := uint32(1); i <= 21; i++ {
				r.Supersedes = append(r.Supersedes, i)
			}
		}},
		{"supersedes zero", func(r *decisionv1.RecordDecisionRequest) { r.Supersedes = []uint32{0} }},
		{"supersedes an unknown ID", func(r *decisionv1.RecordDecisionRequest) { r.Supersedes = []uint32{99} }},
		{"supersedes the ID of the new decision", func(r *decisionv1.RecordDecisionRequest) { r.Supersedes = []uint32{3} }},
		{"supersedes a duplicate", func(r *decisionv1.RecordDecisionRequest) { r.Supersedes = []uint32{1, 1} }},
		{"supersedes a staged decision", func(r *decisionv1.RecordDecisionRequest) { r.Supersedes = []uint32{2} }},
	}
	for _, c := range cases {
		_, err := recordFull(t, ada, c.mod)
		wantCode(t, c.name, err, connect.CodeInvalidArgument)
	}
	// The limits themselves are fine.
	mustRecordFull(t, ada, func(r *decisionv1.RecordDecisionRequest) {
		r.Title, r.Context, r.Consequences = strings.Repeat("x", 120), strings.Repeat("ä", 10000), strings.Repeat("y", 10000)
	})
	if ds := listDecisions(t, ada, &decisionv1.ListDecisionsRequest{}); len(ds) != 3 {
		t.Fatalf("a refused decision was recorded: %v", ds)
	}
	// A staged decision may replace a released one; the replaced one shows it at once.
	staged := mustRecordFull(t, ada, func(r *decisionv1.RecordDecisionRequest) { r.SessionId = "s1"; r.Supersedes = []uint32{1} })
	if !staged.GetStaged() || !slices.Equal(staged.GetSupersedes(), []uint32{1}) {
		t.Fatalf("staged: %v", staged)
	}
	if got := listDecisions(t, ada, &decisionv1.ListDecisionsRequest{AfterId: 0, Limit: 1}); !slices.Equal(got[0].GetSupersededBy(), []uint32{staged.GetId()}) {
		t.Errorf("decision 1: superseded by %v", got[0].GetSupersededBy())
	}
}

// A staged decision changes with its new fields until the release; a field that is left out is
// cleared. The same command with other content fails, and a member who did not take part sees a
// stub without any of the new fields. A change cannot name the decision itself or a later one.
func TestDecisionSectionsStaged(t *testing.T) {
	t.Parallel()
	m := newMeetingArgs(t, "-release-grace-period", "1h")
	ada := m.join("Ada", kHuman)
	carl := m.register("Carl", kHuman).ParticipantID
	recordDecision(t, m.a(ada), "Released.", "")
	d := mustRecordFull(t, m.a(ada), func(r *decisionv1.RecordDecisionRequest) {
		r.SessionId, r.Title, r.Context, r.Consequences = m.sid, "Hiring", "We lack people.", "Two new roles."
		r.Supersedes = []uint32{1}
	})
	change := &decisionv1.ChangeDecisionRequest{CommandId: coreapi.NewCommandID(), Id: d.GetId(), SessionId: m.sid, Text: "We hire three people.",
		AuthorParticipantId: ada, Title: "Hiring plan", Context: "We lack people and budget.", Consequences: "Three new roles."}
	res, err := m.a(ada).Decision.ChangeDecision(m.ctx(), change)
	if err != nil {
		t.Fatal(err)
	}
	if c := res.GetDecision(); c.GetTitle() != "Hiring plan" || c.GetContext() != "We lack people and budget." ||
		c.GetConsequences() != "Three new roles." || len(c.GetSupersedes()) != 0 || !c.GetStaged() {
		t.Fatalf("changed: %v", c)
	}
	again, err := m.a(ada).Decision.ChangeDecision(m.ctx(), change)
	if err != nil || !again.GetDuplicate() {
		t.Fatalf("repeat: %v, %v", again, err)
	}
	change.Title = "Other"
	_, err = m.a(ada).Decision.ChangeDecision(m.ctx(), change)
	wantCode(t, "same command, other title", err, connect.CodeAlreadyExists)

	for _, c := range []struct {
		name string
		sup  []uint32
	}{{"itself", []uint32{d.GetId()}}, {"a later decision", []uint32{d.GetId() + 1}}, {"duplicate", []uint32{1, 1}}, {"unknown", []uint32{42}}} {
		_, err = m.a(ada).Decision.ChangeDecision(m.ctx(), &decisionv1.ChangeDecisionRequest{CommandId: coreapi.NewCommandID(), Id: d.GetId(),
			SessionId: m.sid, Text: "x", AuthorParticipantId: ada, Supersedes: c.sup})
		wantCode(t, "change supersedes "+c.name, err, connect.CodeInvalidArgument)
	}

	stub := listDecisions(t, m.a(carl), &decisionv1.ListDecisionsRequest{AfterId: 1})
	if len(stub) != 1 || !isStub(2, stub[0]) || stub[0].GetTitle() != "" || stub[0].GetContext() != "" || stub[0].GetConsequences() != "" ||
		len(stub[0].GetSupersedes()) != 0 || len(stub[0].GetSupersededBy()) != 0 {
		t.Fatalf("stub: %v", stub)
	}
	if raw := contracttest.Git(t, m.srv.ArchiveDir(), "show", "HEAD:decisions/000002.yaml"); raw != string(recordscheck.Stub("office.decision.v1")) {
		t.Errorf("the archive holds more than the stub:\n%s", raw)
	}
}

// The records check, which the push check uses, owns every rule of the file.
func TestDecisionSectionsCheck(t *testing.T) {
	t.Parallel()
	const d = "office.decision.v1"
	with := func(extra string) string { return replace(t, decisionFile, "id: 1\n", "id: 5\n"+extra) }
	long := func(n int) string { return strings.Repeat("x", n) }
	runChecks(t, recordscheck.Validate, []checkCase{
		{"the old form", d, "decisions/000005.yaml", with(""), ""},
		{"all sections", d, "decisions/000005.yaml", with("title: Release day\ncontext: |-\n  Why.\n\n  More.\nconsequences: Less risk.\nsupersedes:\n  - 1\n  - 4\n"), ""},
		{"a title with a line break", d, "decisions/000005.yaml", with("title: \"a\\nb\"\n"), "title must be one line"},
		{"a title with spaces around", d, "decisions/000005.yaml", with("title: \" a\"\n"), "spaces around"},
		{"a title too long", d, "decisions/000005.yaml", with("title: " + long(121) + "\n"), "longer than 120"},
		{"a context too long", d, "decisions/000005.yaml", with("context: " + long(10001) + "\n"), "context is longer than 10000"},
		{"consequences too long", d, "decisions/000005.yaml", with("consequences: " + long(10001) + "\n"), "consequences is longer than 10000"},
		{"supersedes itself", d, "decisions/000005.yaml", with("supersedes: [5]\n"), "the decision itself"},
		{"supersedes a later decision", d, "decisions/000005.yaml", with("supersedes: [6]\n"), "later than this decision"},
		{"supersedes zero", d, "decisions/000005.yaml", with("supersedes: [0]\n"), "ID 0"},
		{"supersedes twice", d, "decisions/000005.yaml", with("supersedes: [2, 2]\n"), "more than once"},
		{"too many supersedes", d, "decisions/000005.yaml", with("supersedes: [" + strings.TrimSuffix(strings.Repeat("1, ", 21), ", ") + "]\n"), "more than 20"},
		{"a stored superseded_by", d, "decisions/000005.yaml", with("superseded_by: [6]\n"), "never stores"},
		{"a stored status is an unknown field", d, "decisions/000005.yaml", with("status: superseded\n"), ""},
	})
}

// The wiki description uses the title of a decision when it has one.
func TestDecisionSectionsDescription(t *testing.T) {
	t.Parallel()
	const d = "office.decision.v1"
	got, ok := recordsdescribe.Describe(d, "decisions/000001.yaml", []byte(decisionFile+"title: Language\n"))
	if !ok || got.Title != "Language" || got.Summary != "Use Go for every component." {
		t.Errorf("with a title: %+v, %v", got, ok)
	}
	got, ok = recordsdescribe.Describe(d, "decisions/000001.yaml", []byte(decisionFile))
	if !ok || got.Title != "Use Go for every component." || got.Summary != "" {
		t.Errorf("without a title: %+v, %v", got, ok)
	}
}

// A push of a decision file with the new fields is accepted, and a push of an invalid one is
// refused with the reasons of the check.
func TestDecisionSectionsPush(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	writeDoc(t, ada, "documents/seed.md", "seed\n")
	before := mainOf(t, srv, contracttest.DefaultTenant)
	p := newPusher(t, srv, ada, "Ada", contracttest.DefaultTenant)
	p.commitFile("decisions/000001.yaml", decisionFile+"title: Language\ncontext: Why.\nconsequences: What.\nsupersedes: []\n")
	p.commitFile("decisions/000002.yaml", strings.NewReplacer("id: 1", "id: 2", "command_id: c-1", "command_id: c-2").Replace(decisionFile)+"supersedes: [1]\n")
	bad := strings.Replace(decisionFile, "id: 1", "id: 3", 1) + "title: \"a\\nb\"\nsupersedes: [3, 7]\n"
	p.commitFile("decisions/000003.yaml", bad)
	out, code := p.push()
	refused(t, srv, contracttest.DefaultTenant, before, out, code, "remote:", "title must be one line", "the decision itself", "later than this decision")
	p.commitFile("decisions/000003.yaml", strings.NewReplacer("id: 1", "id: 3", "command_id: c-1", "command_id: c-3").Replace(decisionFile)+"title: Third\nsupersedes: [1, 2]\n")
	p.mustPush()
	// The hub takes over a push in the background, so the decisions appear shortly after it.
	waitFor(t, "the pushed decisions", func() bool {
		return len(listDecisions(t, ada, &decisionv1.ListDecisionsRequest{})) == 3
	})
	ds := listDecisions(t, ada, &decisionv1.ListDecisionsRequest{})
	wantIDs(t, "pushed decisions", ds, 1, 2, 3)
	if ds[0].GetTitle() != "Language" || !slices.Equal(ds[0].GetSupersededBy(), []uint32{2, 3}) || !slices.Equal(ds[2].GetSupersedes(), []uint32{1, 2}) {
		t.Errorf("pushed decisions: %v", ds)
	}
}
