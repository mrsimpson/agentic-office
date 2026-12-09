package portal

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	"github.com/mrsimpson/agentic-office/hub/portal/web"
	decisionv1 "github.com/mrsimpson/agentic-office/hub/records/decision/api"
	"github.com/mrsimpson/agentic-office/hub/records/decision/api/decisionv1connect"
	minutesv1 "github.com/mrsimpson/agentic-office/hub/records/minutes/api"
	"github.com/mrsimpson/agentic-office/hub/records/minutes/api/minutesv1connect"
	notev1 "github.com/mrsimpson/agentic-office/hub/records/note/api"
	"github.com/mrsimpson/agentic-office/hub/records/note/api/notev1connect"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/sessionstreamv1connect"
	taskv1 "github.com/mrsimpson/agentic-office/hub/tasks/api"
	"github.com/mrsimpson/agentic-office/hub/tasks/api/taskv1connect"
	wikiv1 "github.com/mrsimpson/agentic-office/hub/wiki/api"
	"github.com/mrsimpson/agentic-office/hub/wiki/api/wikiv1connect"
)

// markdown renders minutes, decisions and notes. Raw HTML and unsafe links are left out.
var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

func markdownHTML(s string) template.HTML {
	var b bytes.Buffer
	if err := markdown.Convert([]byte(s), &b); err != nil {
		return template.HTML(template.HTMLEscapeString(s))
	}
	return template.HTML(b.String()) // goldmark leaves out raw HTML and unsafe links
}

const timeLayout = "2006-01-02 15:04"

// heading names the session on its page: the title of an imported conversation, else the ID.
func (v sessionView) heading() string {
	if v.ImportTitle != "" {
		return v.ImportTitle
	}
	return v.SessionId
}

// sessionView is one session as the page shows it, built from its log and its records.
type sessionView struct {
	SessionId, Started, Ended string
	Running                   bool
	Source, ImportTitle       string // set for an imported session
	Importer                  string
	Original                  string // the original period of an imported conversation, or empty
	Participants              []participantChip
	Lines                     []lineView
	Minutes                   template.HTML
	MinutesRunning            bool // the minutes are the running minutes of the log, not stored ones
	Decisions, Notes          []recordView
	Tasks                     []taskView
	Release                   *releaseView
	Edit                      *editView  // the trim and delete controls of an ended session
	Panel                     *panelView // where the minutes are in the wiki; nil when the page cannot tell
	// Limited is set for a member who may not read the session: the page shows only what the
	// session released.
	Limited bool
}

// viewLink is one item of the sub-navigation of the session page.
type viewLink struct {
	Id, Label, Hint string // Hint is a count, or the release state
	On              bool
}

// Nav returns the items of the sub-navigation. active is the view that the copy of the navigation
// belongs to: every view holds its own copy, so the item that is marked current is always right,
// although the page switches the views with CSS only.
func (v sessionView) Nav(active string) []viewLink {
	count := func(n int) string { return strconv.Itoa(n) }
	rel := ""
	if v.Release != nil {
		rel = v.Release.State
	}
	items := []viewLink{{Id: "minutes", Label: "Minutes"},
		{Id: "decisions", Label: "Decisions and tasks", Hint: count(len(v.Decisions) + len(v.Tasks))},
		{Id: "notes", Label: "Notes", Hint: count(len(v.Notes))},
		{Id: "transcript", Label: "Transcript", Hint: count(len(v.Lines))},
		{Id: "release", Label: "Release", Hint: rel}}
	for i := range items {
		items[i].On = items[i].Id == active
	}
	return items
}

// panelView tells whether the minutes of a session are in the wiki, and where. It holds only what
// the wiki interface and the release say.
type panelView struct {
	// State is one of: running (the session runs), unstored (the session stored no minutes),
	// staged (the session is not released, and the wiki holds released artifacts only), waiting
	// (released, but the wiki does not have the file yet), queue (in the wiki and in the ingest
	// queue), ingested (an ingested date covers them, dec-ingest-state), unknown (the portal
	// cannot tell).
	State string
	// Ingested is the ingested date that covers the minutes, when they are ingested.
	Ingested string
	// Path is the file of the stored minutes in the archive; Href its page in the wiki.
	Path, Href, QueueHref string
	Stored                string // when the hub stored the minutes
	Written, Released     string // from the trust data of the wiki
	ReleasedBy            *authorView
	CitedBy               []citeView
	Links                 []linkView
	Backlinks             []entryView
}

// citeView is a document that cites the minutes. Changed is when the document was last changed;
// Older is set when it is older than its newest cited source, so the minutes may hold more than
// the document says.
type citeView struct {
	entryView
	Changed, Newest string
	Older           bool
}

// maxCitedChecked is the most citing documents whose trust data the page reads.
const maxCitedChecked = 8

// editView is the trim and delete part of the page of an ended session (dec-session-trim-delete).
type editView struct {
	Deleted, Trimmed                           bool
	TrimmedAfter, EndId                        uint32
	Choices                                    []choiceView
	TrimPath, DeletePath, RestorePath          string
	TrimCommand, DeleteCommand, RestoreCommand string
}

// choiceView is one sentence that a trim can keep as the last one.
type choiceView struct {
	EventId  uint32
	Label    string
	Selected bool
}

type lineView struct {
	EventId          uint32
	Time, Speaker    string
	SpeakerId        string
	Agent, Corrected bool
	CorrectedBy      string // the display name of the author of the last correction
	Text             string
}

type recordView struct {
	Id     uint32
	Author string
	Time   string
	Text   template.HTML
	Tags   []string // only notes have tags
	// Only decisions have the rest: the optional sections of an Architecture Decision Record.
	Title                    string
	Context, Consequences    template.HTML
	Supersedes, SupersededBy []uint32
}

type taskView struct {
	Ref, Title, Status, Assignee string
}

// session serves the page of one session. The session stream decides who may read it; the
// records of the session come from their interfaces, filtered by the session (dec-web-portal).
func (h *Handler) session(w http.ResponseWriter, r *http.Request, c *backend, tenant, escaped string) {
	sid, err := url.PathUnescape(escaped)
	if err != nil || sid == "" {
		h.fail(w, http.StatusNotFound, "Not found", "There is no such session for you.")
		return
	}
	// A trim has no notice of its own: the page of a trimmed session always says so (data-trimmed).
	notice := map[string]string{"released": "The session is released. Every member of the tenant sees its artifacts now.",
		"held":      "The session is held. The hub does not release it; a human who took part releases it later.",
		"discarded": "The artifact is discarded. Everyone reads the file that holds its path now.",
		"deleted":   "The session is deleted. It is not in the session list any more; restore it to show it again.",
		"restored":  "The session is restored."}[r.URL.Query().Get("done")]
	h.sessionPage(w, r, c, tenant, sid, pageExtra{notice: notice})
}

// sessionPage renders the page of a session, with what a form adds to it. A member who may not
// read the session sees only what it released.
func (h *Handler) sessionPage(w http.ResponseWriter, r *http.Request, c *backend, tenant, sid string, extra pageExtra) {
	if extra.status == 0 {
		extra.status = http.StatusOK
	}
	ck, _ := r.Cookie(web.CookieName)
	cc := connect.NewClient(h.opts.Hub, auth.StaticToken(ck.Value), auth.Tenant(tenant))
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	// The log, in pages. A sentence off the record comes as a placeholder without text.
	stream := sessionstreamv1connect.NewSessionStreamServiceClient(cc)
	var evs []*sessionstreamv1.Event
	for after := uint32(0); ; {
		res, err := stream.GetEvents(ctx, &sessionstreamv1.GetEventsRequest{SessionId: sid, AfterEventId: after, Limit: 1000})
		if connect.CodeOf(err) == connect.CodeNotFound {
			// The released artifacts of a session are for every member (concept-session-release).
			if rel, rerr := release(ctx, cc, tenant, sid); rerr == nil {
				data := map[string]any{"Title": sid, "Section": "Session", "Mode": "session",
					"Session": sessionView{SessionId: sid, Limited: true, Release: rel}, "Back": web.SessionsPath(tenant)}
				h.render(w, extra.status, c.me, web.SessionsPath(tenant), tenant, data)
				return
			}
		}
		if err != nil {
			h.denied(w, err)
			return
		}
		evs = append(evs, res.GetEvents()...)
		if !res.GetMore() || len(res.GetEvents()) == 0 {
			break
		}
		after = res.GetEvents()[len(res.GetEvents())-1].GetId()
	}
	if len(evs) == 0 {
		h.fail(w, http.StatusNotFound, "Not found", "There is no such session for you.")
		return
	}
	v := viewOf(sid, evs)

	// The records of the session.
	minutes, err := listAll(func(after uint32) ([]*minutesv1.Minutes, error) {
		res, err := minutesv1connect.NewMinutesServiceClient(cc).ListMinutes(ctx, &minutesv1.ListMinutesRequest{AfterId: after, SessionId: sid, Limit: 100})
		return res.GetMinutes(), err
	}, (*minutesv1.Minutes).GetId)
	if err != nil {
		h.denied(w, err)
		return
	}
	var stored *minutesv1.Minutes
	if len(minutes) > 0 {
		stored = minutes[len(minutes)-1]
		v.Minutes, v.MinutesRunning = markdownHTML(stored.GetText()), false
	}
	decisions, err := listAll(func(after uint32) ([]*decisionv1.Decision, error) {
		res, err := decisionv1connect.NewDecisionServiceClient(cc).ListDecisions(ctx, &decisionv1.ListDecisionsRequest{AfterId: after, SessionId: sid, Limit: 100})
		return res.GetDecisions(), err
	}, (*decisionv1.Decision).GetId)
	if err != nil {
		h.denied(w, err)
		return
	}
	for _, d := range decisions {
		v.Decisions = append(v.Decisions, recordView{Id: d.GetId(), Author: d.GetAuthorParticipantId(),
			Time: d.GetTime().AsTime().UTC().Format(timeLayout), Text: markdownHTML(d.GetText()),
			Title: d.GetTitle(), Context: markdownHTML(d.GetContext()), Consequences: markdownHTML(d.GetConsequences()),
			Supersedes: d.GetSupersedes(), SupersededBy: d.GetSupersededBy()})
	}
	notes, err := listAll(func(after uint32) ([]*notev1.Note, error) {
		res, err := notev1connect.NewNoteServiceClient(cc).ListNotes(ctx, &notev1.ListNotesRequest{AfterId: after, SessionId: sid, Limit: 100})
		return res.GetNotes(), err
	}, (*notev1.Note).GetId)
	if err != nil {
		h.denied(w, err)
		return
	}
	for _, n := range notes {
		v.Notes = append(v.Notes, recordView{Id: n.GetId(), Author: n.GetAuthorParticipantId(),
			Time: n.GetTime().AsTime().UTC().Format(timeLayout), Text: markdownHTML(n.GetText()), Tags: n.GetTags()})
	}
	tasks := taskv1connect.NewTaskServiceClient(cc)
	for token := ""; ; {
		res, err := tasks.ListTasks(ctx, &taskv1.ListTasksRequest{SessionId: sid, PageToken: token})
		if err != nil {
			h.denied(w, err)
			return
		}
		for _, t := range res.GetTasks() {
			v.Tasks = append(v.Tasks, taskView{Ref: t.GetRef(), Title: t.GetTitle(), Status: statusName(t.GetStatus()),
				Assignee: t.GetAssigneeParticipantId()})
		}
		if token = res.GetNextPageToken(); token == "" {
			break
		}
	}
	if v.Release, err = release(ctx, cc, tenant, sid); err != nil {
		h.denied(w, err)
		return
	}
	// The controls are for a human who took part and for a human tenant admin, while nothing is
	// released (dec-session-trim-delete); the hub decides in every case.
	m, _ := c.me.membership(tenant)
	if v.Edit != nil && (v.Release.State == "released" || !c.me.Human || !(v.Release.MayRelease || m.GetTenantAdmin())) {
		v.Edit = nil
	}
	if v.Edit != nil {
		v.Edit.TrimPath, v.Edit.DeletePath, v.Edit.RestorePath = web.TrimPath(tenant, sid), web.DeletePath(tenant, sid), web.RestorePath(tenant, sid)
		v.Edit.TrimCommand, v.Edit.DeleteCommand, v.Edit.RestoreCommand = commandID(), commandID(), commandID()
	}
	v.Release.CSRF = csrf(ck.Value)
	v.Panel = minutesPanel(ctx, cc, tenant, v.Running, stored)
	if q := extra.refusal; q != nil {
		v.Release.Quotes, v.Release.QuoteToken, v.Release.AnywayCommand = q.GetQuotes(), q.GetQuoteToken(), extra.refusedCmd
	}
	h.render(w, extra.status, c.me, web.SessionsPath(tenant), tenant, map[string]any{"Title": v.heading(), "Section": "Session", "Mode": "session",
		"Session": v, "Back": web.SessionsPath(tenant), "CSRF": csrf(ck.Value), "Notice": extra.notice, "Error": extra.error})
}

// minutesPanel answers "are the minutes of this session in the wiki, and where?" with what the
// wiki interface says about the file of the stored minutes. The wiki holds released artifacts
// only, so minutes that wait for the release are not there yet. A failed call gives the state
// "unknown": the page says that it cannot tell.
func minutesPanel(ctx context.Context, cc *connect.Client, tenant string, running bool, stored *minutesv1.Minutes) *panelView {
	p := &panelView{QueueHref: web.WikiQueuePath(tenant)}
	switch {
	case running:
		p.State = "running"
		return p
	case stored == nil:
		p.State = "unstored"
		return p
	}
	p.Path = fmt.Sprintf("minutes/%06d.yaml", stored.GetId())
	p.Stored = formatTime(stored.GetTime())
	if stored.GetStaged() {
		p.State = "staged"
		return p
	}
	wiki := wikiv1connect.NewWikiServiceClient(cc)
	res, err := wiki.GetArtifact(ctx, &wikiv1.GetArtifactRequest{Path: p.Path})
	if code := connect.CodeOf(err); code == connect.CodeNotFound || code == connect.CodeInvalidArgument {
		p.State = "waiting" // the view of the wiki follows the release a moment later
		return p
	}
	if err != nil {
		p.State = "unknown"
		return p
	}
	p.Href = web.WikiArtifactPath(tenant, p.Path)
	t := trustOf(res.GetTrust())
	p.Written, p.Released, p.ReleasedBy = t.LastChange, t.ReleasedAt, t.ReleasedBy
	p.Links, p.Backlinks = links(tenant, res.GetLinks()), entries(tenant, res.GetBacklinks())
	for i, a := range res.GetCitedBy() {
		c := citeView{entryView: entryOf(tenant, a)}
		if i < maxCitedChecked {
			// The trust data of the citing document tells whether a source is newer than the page.
			if doc, err := wiki.GetArtifact(ctx, &wikiv1.GetArtifactRequest{Path: a.GetPath()}); err == nil {
				tr := doc.GetTrust()
				c.Changed, c.Newest = formatTime(tr.GetLastChange()), formatTime(tr.GetNewestSourceTime())
				c.Older = tr.GetNewestSourceTime() != nil && tr.GetLastChange() != nil &&
					tr.GetNewestSourceTime().AsTime().After(tr.GetLastChange().AsTime())
			}
		}
		p.CitedBy = append(p.CitedBy, c)
	}
	p.State = "queue"
	if !res.GetQueued() {
		p.State, p.Ingested = "ingested", formatTime(res.GetIngestedUntil())
	}
	return p
}

// listAll reads every page of a list of records that pages by the ID of the last record.
func listAll[T any](page func(after uint32) ([]T, error), id func(T) uint32) ([]T, error) {
	var all []T
	for after := uint32(0); ; {
		got, err := page(after)
		if err != nil {
			return nil, err
		}
		all = append(all, got...)
		if len(got) == 0 {
			return all, nil
		}
		after = id(got[len(got)-1])
	}
}

func statusName(s taskv1.TaskStatus) string {
	switch s {
	case taskv1.TaskStatus_TASK_STATUS_OPEN:
		return "open"
	case taskv1.TaskStatus_TASK_STATUS_IN_PROGRESS:
		return "in progress"
	case taskv1.TaskStatus_TASK_STATUS_DONE:
		return "done"
	case taskv1.TaskStatus_TASK_STATUS_CANCELLED:
		return "cancelled"
	}
	return "unknown"
}

// viewOf builds the header, the transcript and the running minutes from the log. A sentence off
// the record is a placeholder without text and does not appear; a correction replaces the text.
func viewOf(sid string, evs []*sessionstreamv1.Event) sessionView {
	v := sessionView{SessionId: sid, Started: evs[0].GetTime().AsTime().UTC().Format(timeLayout), Running: true}
	names := map[string]participantChip{}
	lines := map[uint32]int{} // event ID of an utterance -> index in v.Lines
	var minutes string
	var originalFrom, originalTo time.Time // the original period of the imported utterances shown
	// The latest trim and delete count (dec-session-trim-delete); a trim at or after session.ended
	// removes the cut.
	var endID, cut uint32
	deleted := false
	for _, ev := range evs {
		switch p := ev.GetPayload().(type) {
		case *sessionstreamv1.Event_SessionEnded:
			endID = ev.GetId()
		case *sessionstreamv1.Event_SessionTrimmed:
			cut = p.SessionTrimmed.GetLastEventId()
			if cut >= endID {
				cut = 0
			}
		case *sessionstreamv1.Event_SessionDeleted:
			deleted = true
		case *sessionstreamv1.Event_SessionRestored:
			deleted = false
		}
	}
	var all []lineView
	for _, ev := range evs {
		if cut != 0 && ev.GetId() > cut {
			if _, ok := ev.GetPayload().(*sessionstreamv1.Event_SessionEnded); !ok {
				// The trim cut it off. A sentence stays a choice for a later trim.
				if u := ev.GetUtteranceFinal(); u != nil && !u.GetOffTheRecord() {
					who := names[u.GetParticipantId()]
					if who.Name == "" {
						who.Name = u.GetParticipantId()
					}
					all = append(all, lineView{EventId: ev.GetId(), Time: ev.GetTime().AsTime().UTC().Format("15:04:05"), Speaker: who.Name, Text: u.GetText()})
				}
				continue
			}
		}
		switch p := ev.GetPayload().(type) {
		case *sessionstreamv1.Event_SessionImported:
			v.Source, v.ImportTitle, v.Importer = p.SessionImported.GetSource(), p.SessionImported.GetTitle(), ev.GetActorParticipantId()
		case *sessionstreamv1.Event_ParticipantJoined:
			j := p.ParticipantJoined
			if _, seen := names[j.GetParticipantId()]; seen {
				continue
			}
			name := j.GetDisplayName()
			if name == "" {
				name = j.GetParticipantId()
			}
			chip := participantChip{ParticipantId: j.GetParticipantId(), Name: name,
				Agent: j.GetKind() == sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT, Imported: j.GetImported(), Guest: j.GetGuest()}
			names[j.GetParticipantId()] = chip
			v.Participants = append(v.Participants, chip)
		case *sessionstreamv1.Event_UtteranceFinal:
			u := p.UtteranceFinal
			if u.GetOffTheRecord() {
				continue
			}
			at := ev.GetTime()
			if u.GetOriginalTime() != nil {
				at = u.GetOriginalTime()
				if t := at.AsTime(); originalFrom.IsZero() || t.Before(originalFrom) {
					originalFrom = t
				}
				if t := at.AsTime(); t.After(originalTo) {
					originalTo = t
				}
			}
			who := names[u.GetParticipantId()]
			if who.Name == "" {
				who.Name = u.GetParticipantId()
			}
			lines[ev.GetId()] = len(v.Lines)
			v.Lines = append(v.Lines, lineView{EventId: ev.GetId(), Time: at.AsTime().UTC().Format("15:04:05"), Speaker: who.Name,
				SpeakerId: u.GetParticipantId(), Agent: who.Agent, Text: u.GetText()})
			all = append(all, v.Lines[len(v.Lines)-1])
		case *sessionstreamv1.Event_UtteranceCorrected:
			if i, ok := lines[p.UtteranceCorrected.GetUtteranceEventId()]; ok && !p.UtteranceCorrected.GetOffTheRecord() {
				who := names[ev.GetActorParticipantId()]
				if who.Name == "" {
					who.Name = ev.GetActorParticipantId()
				}
				v.Lines[i].Text, v.Lines[i].Corrected, v.Lines[i].CorrectedBy = p.UtteranceCorrected.GetText(), true, who.Name
			}
		case *sessionstreamv1.Event_UtteranceOffTheRecord:
			// The hub sends the original as a placeholder already; drop a line that came before.
			if i, ok := lines[p.UtteranceOffTheRecord.GetUtteranceEventId()]; ok {
				v.Lines[i].Text, v.Lines[i].Corrected, v.Lines[i].CorrectedBy = "", false, ""
			}
		case *sessionstreamv1.Event_MinutesUpdated:
			minutes = p.MinutesUpdated.GetText()
		case *sessionstreamv1.Event_SessionEnded:
			v.Running, v.Ended = false, ev.GetTime().AsTime().UTC().Format(timeLayout)
		}
	}
	if !originalFrom.IsZero() {
		v.Original = originalFrom.UTC().Format(timeLayout) + " to " + originalTo.UTC().Format(timeLayout)
	}
	kept := v.Lines[:0]
	for _, l := range v.Lines {
		if l.Text != "" {
			kept = append(kept, l)
		}
	}
	v.Lines = kept
	if minutes != "" {
		v.Minutes, v.MinutesRunning = markdownHTML(minutes), true
	}
	if !v.Running {
		e := &editView{Deleted: deleted, Trimmed: cut != 0, TrimmedAfter: cut, EndId: endID}
		// A sentence is kept with everything that follows it up to the next sentence, for example
		// the minutes that were written meanwhile. The last sentence is no choice: it is "keep
		// everything".
		for i, l := range all[:max(len(all)-1, 0)] {
			if l.Text == "" {
				continue // a sentence off the record is no choice
			}
			text := []rune(l.Text)
			if len(text) > 60 {
				text = append(text[:60], '…')
			}
			upTo := all[i+1].EventId - 1
			e.Choices = append(e.Choices, choiceView{EventId: upTo, Label: l.Time + " " + l.Speaker + ": " + string(text), Selected: cut == upTo})
		}
		v.Edit = e
	}
	return v
}
