// Package tools is the contract of the MCP server (if-mcp): the instructions for the MCP client,
// the tools with their names, descriptions and hints, and their input types, from which the SDK
// builds the input schemas. The MCP server (client/mcp) implements the tools.
//
// Conventions:
//
//   - Tool names use "_" where the architecture writes "." (meeting_join for meeting.join),
//     because many MCP clients and model APIs allow only letters, digits, "_" and "-".
//   - A tool result is one JSON object, as text content and as structured content. It has the
//     same shape as the output of the matching CLI command with --json. Session commands return
//     {"event": …, "duplicate": …}, with the event in the form of its line in the local log.
//   - Errors set isError and have the form {"error":{"code":…,"message":…}} (ErrorJSON): the
//     Connect code of the server, or one of the codes here. Arguments that do not match the
//     input schema are usage errors, too.
//   - Session tools take an optional "session". Default: the --session flag or OFFICE_SESSION,
//     else the only session this participant joined from this machine.
package tools

import (
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
)

// Error codes of a failed tool besides the Connect codes of the hub.
const (
	CodeUsage     = "usage"
	CodeNoKey     = "no_key"
	CodeNoSession = "no_session"
	CodeError     = "error"
)

// ErrorJSON is the result of a failed tool: {"error":{"code":…,"message":…}}. detail adds
// fields to the error object, for example "quotes" and "quoteToken" of a release refused because
// of quotes.
func ErrorJSON(code, message string, detail map[string]any) map[string]any {
	e := map[string]any{"code": code, "message": message}
	for k, v := range detail {
		e[k] = v
	}
	return map[string]any{"error": e}
}

func ptr[T any](v T) *T { return &v }

// Instructions are sent to the MCP client when it connects. Many clients show them to the model.
const Instructions = `You take part in a meeting of the agentic office as a participant. You read what happens from a local file and act through these tools.

1. Call meeting_join with the session ID. It returns "logPath", the local session log. While this MCP server runs, it copies every event of the session into that file. The copy stops when this server stops, when you leave, or when the session ends.
2. Follow the file in the background with a filter, and react only to what matters to you. Do not wait for the tools to tell you about new events; they do not.
3. Act with the tools. Each tool answers at once. A session command returns {"event": …, "duplicate": …}: the event it created, in the same form as its line in the log. So you can find your own actions in the log.

` + LogHelp

// LogHelp explains the local log. It is part of the instructions and of the description of
// meeting_join, because not every client shows the instructions to the model.
const LogHelp = `How to read the log file:
- One JSON object per line, append-only. "id" is a number that grows by 1 per event; "type" is the dotted event type; "actorParticipantId" is who caused it; the payload is in a field named after the type in camelCase, for example {"id":7,"type":"utterance.final","actorParticipantId":"ada","utteranceFinal":{"participantId":"ada","text":"…"}}.
- Follow it in the background, for example:
  tail -n +1 -f "$LOG" | grep --line-buffered '"type":"turn.end"\|"type":"addressed"'
  or read it again from time to time and keep the last id you handled:
  jq -c 'select(.id > 41 and (.type == "utterance.final" or .type == "addressed"))' "$LOG"
- Event types: utterance.final (someone said or typed a sentence), utterance.off_the_record (the speaker marked a sentence off the record: never use or repeat that sentence, not in minutes, decisions or notes; the original line stays in your file), utterance.corrected (someone corrected the text of the sentence with the ID utteranceEventId; the new text replaces the heard text, the actor is the author of the correction, the last one counts, and the original line stays in your file; if the sentence went off the record, no correction may be used either), turn.end (a speaker finished; a good moment to answer), addressed (someone named a participant; check addressed.participantId), silence.long, hand.raised, minutes.updated, artifact.created and artifact.changed (someone wrote an artifact), artifact.focused, participant.joined, participant.left, participant.paused, participant.resumed, session.ended (the last line; the file is complete), session.imported and import.completed (the session was imported from another tool, see session_import; its speakers are not registered participants and the hub cannot check what they said).
- Usually filter for turn.end and addressed, and read the utterance.final lines before them for the context.
- IDs have no gaps. If you see a gap (43 after 41), read the missing events with meeting_events (after 41). meeting_events also works without the file, if you poll it with your last id.`

// drafts ends the description of every task tool.
const drafts = ` Tasks are local drafts in the hub for now; later the hub syncs them with the team's task tool (for example GitHub issues), and the ref then names the synced task. Treat a ref as opaque.`

// Annotations: hints for clients. Session commands change the meeting (Additive); reads do
// not (ReadOnly).
var (
	ReadOnly = &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)}
	Additive = &sdk.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: ptr(false)}
	// Destructive removes something.
	Destructive = &sdk.ToolAnnotations{DestructiveHint: ptr(true), OpenWorldHint: ptr(false)}
)

// MeetingPause is the tool meeting_pause.
var MeetingPause = &sdk.Tool{Name: "meeting_pause", Title: "Pause", Annotations: Additive,
	Description: `Pause your capture (participant.paused). For humans whose speech is transcribed; an agent rarely needs it. Returns {"event", "duplicate"}.`}

// MeetingResume is the tool meeting_resume.
var MeetingResume = &sdk.Tool{Name: "meeting_resume", Title: "Resume", Annotations: Additive,
	Description: `End a pause (participant.resumed). Returns {"event", "duplicate"}.`}

// MeetingEnd is the tool meeting_end.
var MeetingEnd = &sdk.Tool{Name: "meeting_end", Title: "End the meeting for everyone", Annotations: Additive,
	Description: `End the session for all participants. session.ended becomes the last line of every log. Only do this when asked to. Returns {"event", "duplicate", "release": {"state", "deadline"}}: what the session created waits in its staging area until a human who took part releases it (session_release), or until the deadline; a session without humans is released at once ("state": "released"). With release=true (humans only) the session is released right after the end, and the result also has "released" as session_release returns it.`}

// SessionRelease is the tool session_release.
var SessionRelease = &sdk.Tool{Name: "session_release", Title: "Release an ended session", Annotations: Additive,
	Description: `Release what an ended session created: its staged minutes, notes, decisions, documents and slides move into the artifact repository of the tenant, which every member reads. Only a human who took part may release; an agent is refused. Only do this when your human tells you to. While a staged file repeats a sentence off the record word for word, the hub refuses with an error: {"error": {"code": "failed_precondition", "message", "quotes": [{"path", "line", "utteranceEventId"}], "quoteToken"}}. Nothing is released then; tell your human about every place. Only if your human then decides to release anyway, call session_release again with acceptQuotes set to quoteToken. A release returns {"event", "duplicate", "quotes"}, with the quotes that were accepted.`}

// SessionHold is the tool session_hold.
var SessionHold = &sdk.Tool{Name: "session_hold", Title: "Hold the release of an ended session", Annotations: Additive,
	Description: `Object to the release of an ended session: the hub then does not release it when the grace period ends, and a human releases it later with session_release. Only a human who took part may object; an agent is refused. Only do this when your human tells you to. Returns {"event", "duplicate"}.`}

// MeetingJoin is the tool meeting_join.
var MeetingJoin = &sdk.Tool{Name: "meeting_join", Title: "Join a meeting", Annotations: Additive,
	Description: `Join a meeting session and start copying its events into a local log file. Returns {"sessionId", "participantId", "logPath", "replicatorPid", "event", "duplicate"}. Joining again is safe: you stay the same participant and get the same file. The copy runs as long as this MCP server runs (replicatorPid is the process that writes the file), until you leave or the session ends; call meeting_join again to restart it. If the working directory of this MCP server is a directory that "office sync init" set up, or a worktree of it, the first meeting_join also keeps that clone up to date while the server runs. The result does not change; a problem with the clone never fails the join and goes to the log of the server once.

` + LogHelp}

// MeetingLog is the tool meeting_log.
var MeetingLog = &sdk.Tool{Name: "meeting_log", Title: "Path of the local log", Annotations: ReadOnly,
	Description: `Return the local log file of a session you joined, and whether a replicator writes it now: {"sessionId", "participantId", "logPath", "replicatorRunning"}. If replicatorRunning is false and the session has not ended, call meeting_join again.`}

// MeetingLeave is the tool meeting_leave.
var MeetingLeave = &sdk.Tool{Name: "meeting_leave", Title: "Leave the meeting", Annotations: Additive,
	Description: `Leave the session. The log file gets your participant.left line and then stops growing. Returns {"event", "duplicate"}.`}

// UtteranceSay is the tool utterance_say.
var UtteranceSay = &sdk.Tool{Name: "utterance_say", Title: "Say something", Annotations: Additive,
	Description: `Say something in the meeting (a typed utterance, utterance.final with modality text). The stage shows it, and every participant reads it in their log. Returns {"event", "duplicate"}; event.id is the ID if you want to mark it off the record later.`}

// UtteranceOffTheRecord is the tool utterance_off_the_record.
var UtteranceOffTheRecord = &sdk.Tool{Name: "utterance_off_the_record", Title: "Mark a sentence off the record", Annotations: Additive,
	Description: `Mark one of your own sentences off the record. What is said stays said: this adds an utterance.off_the_record line that points to the sentence. Readers who read the session later get only a placeholder without its text, and nobody may use the sentence in minutes, decisions or notes. You cannot undo it. Give eventId, or last=true for your newest sentence. Returns {"event", "duplicate"}.`}

// UtteranceCorrect is the tool utterance_correct.
var UtteranceCorrect = &sdk.Tool{Name: "utterance_correct", Title: "Correct a transcription error", Annotations: Additive,
	Description: `Correct the text of a sentence of any participant, for example a name, a term or a number that the ears heard wrongly. Use it only when you are sure of the right words, and never to change what a person meant or how they put it. What is said stays said: this adds an utterance.corrected line with the new text and your participant ID as the author; the original line stays in the log. Readers show the corrected text and who corrected it. The last correction counts. It fails for a sentence that is off the record, after session.ended, and for an eventId that is not an utterance.final line. Give eventId (the id of the utterance.final line) and the complete corrected text of the sentence. Returns {"event", "duplicate"}.`}

// SignalTurnEnd is the tool signal_turn_end.
var SignalTurnEnd = &sdk.Tool{Name: "signal_turn_end", Title: "Signal the end of a turn", Annotations: Additive,
	Description: `Signal that a turn ended (turn.end), by default your own. Returns {"event", "duplicate"}.`}

// SignalSilenceLong is the tool signal_silence_long.
var SignalSilenceLong = &sdk.Tool{Name: "signal_silence_long", Title: "Signal a long silence", Annotations: Additive,
	Description: `Signal a long silence (silence.long) of the given duration. Returns {"event", "duplicate"}.`}

// SignalAddressed is the tool signal_addressed.
var SignalAddressed = &sdk.Tool{Name: "signal_addressed", Title: "Signal that someone was addressed", Annotations: Additive,
	Description: `Signal that an utterance mentioned a participant (addressed). Returns {"event", "duplicate"}.`}

// HandRaise is the tool hand_raise.
var HandRaise = &sdk.Tool{Name: "hand_raise", Title: "Raise your hand", Annotations: Additive,
	Description: `Raise your hand (hand.raised), optionally with a topic, to ask for the floor without interrupting. Returns {"event", "duplicate"}.`}

// MinutesUpdate is the tool minutes_update.
var MinutesUpdate = &sdk.Tool{Name: "minutes_update", Title: "Update the minutes", Annotations: Additive,
	Description: `Replace the running minutes of the meeting (minutes.updated). Send the full new text, not a diff. Never include a sentence that is off the record. When the session ends, the hub stores the last version (see minutes_get). Give text, or file for a local file. Returns {"event", "duplicate"}.`}

// StageFocus is the tool stage_focus.
var StageFocus = &sdk.Tool{Name: "stage_focus", Title: "Show an artifact on the stage", Annotations: Additive,
	Description: `Show an artifact on the stage for everyone (artifact.focused): the id of a deck from slides_render, the path of a document or a record (documents/plan.md, decisions/3.md), or "minutes" for the minutes. Use it to present an artifact after you created or changed it in the meeting, and say in the meeting what you changed; do not take the stage while someone else presents. Returns {"event", "duplicate"}.`}

// StageLink is the tool stage_link.
var StageLink = &sdk.Tool{Name: "stage_link", Title: "Create a stage link", Annotations: Additive,
	Description: `Create a read-only link to the stage of the session, for people without a client. Returns {"url", "expiresAt"}.`}

// SlidesCreate is the tool slides_create.
var SlidesCreate = &sdk.Tool{Name: "slides_create", Title: "Create a slide deck", Annotations: Additive,
	Description: `Create a slide deck "slides/<name>.md" in the Slidev format (sli.dev). The path must not exist. Give the deck as content or as a local file. The hub reads a subset of Slidev: slides that "---" ends, the front matter of a slide with a layout (default, cover, intro, center, section, statement, fact, quote, end, none, two-cols, two-cols-header; two-cols takes ::left:: and ::right::), Markdown with tables and code blocks, and the speaker notes as the last HTML comment of a slide. It refuses HTML, scripts, Vue components, images, "{{ }}" outside code and an unknown layout, and the error says why on which slide. The same file opens in Slidev on a computer. Never put a sentence that is off the record into a deck. Give session to link it to a meeting; only a participant may. A deck of a meeting waits for the release of the session: until then the participants can change or remove it (slides_change, slides_remove) and everyone else reads its stub. Returns {"path", "version", "staged", "duplicate"}; show it with stage_focus (artifactId = path).`}

// SlidesChange is the tool slides_change.
var SlidesChange = &sdk.Tool{Name: "slides_change", Title: "Change a slide deck", Annotations: Additive,
	Description: `Replace the content of a slide deck. Give the baseVersion you read with document_get. If someone changed the deck first, the call fails with aborted and gives the current version: read again and redo your change. A deck that waits for the release of its session ("staged": true) changes only with session set to that session, and only for a participant of it. The deck is checked as in slides_create. Returns {"path", "version", "staged", "duplicate"}.`}

// SlidesRemove is the tool slides_remove.
var SlidesRemove = &sdk.Tool{Name: "slides_remove", Title: "Remove a staged slide deck", Annotations: Destructive,
	Description: `Remove a deck that waits for the release of its session, with the rules of slides_change: give the baseVersion you read and the session of the deck. A released deck is not removed here. Returns {"path", "duplicate"}.`}

// DocumentCreate is the tool document_create.
var DocumentCreate = &sdk.Tool{Name: "document_create", Title: "Create a document", Annotations: Additive,
	Description: `Create a text document (Markdown) "documents/<name>.md" in the archive. The path must not exist. Pass session to link it to a meeting you took part in: the log gets artifact.created, and the document waits for the release of the session; until then the participants can change or remove it (document_change, document_remove) and everyone else reads its stub. Never put a sentence that is off the record into it. Front matter that names "schema: office.document.v1" is checked (see the office-memory skill); invalid front matter fails with invalid_argument. Returns {"path", "version", "staged", "duplicate", "hints"}: hints name every relative link that leads nowhere; fix them, the document is written anyway.`}

// DocumentChange is the tool document_change.
var DocumentChange = &sdk.Tool{Name: "document_change", Title: "Change a document", Annotations: Additive,
	Description: `Replace the content of a document. Give the baseVersion you read with document_get. If someone changed the document first, the call fails with aborted and gives the current version: read again and redo your change. A document that waits for the release of its session ("staged": true) changes only with session set to that session, and only for a participant of it. The front matter is checked as in document_create. Returns {"path", "version", "staged", "duplicate", "hints"}: hints name every relative link that leads nowhere; fix them, the document is written anyway.`}

// DocumentRemove is the tool document_remove.
var DocumentRemove = &sdk.Tool{Name: "document_remove", Title: "Remove a staged document", Annotations: Destructive,
	Description: `Remove a document that waits for the release of its session, with the rules of document_change: give the baseVersion you read and the session of the document. A released document is not removed here. Returns {"path", "duplicate"}.`}

// DocumentGet is the tool document_get.
var DocumentGet = &sdk.Tool{Name: "document_get", Title: "Read a document", Annotations: ReadOnly,
	Description: `Read a Markdown or YAML file of the archive by its path. A file that waits for the release of its session has "staged": true and shows its content only to the participants of that session; everyone else reads its stub. Returns {"path", "version", "staged", "content"}.`}

// DocumentList is the tool document_list.
var DocumentList = &sdk.Tool{Name: "document_list", Title: "List documents", Annotations: ReadOnly,
	Description: `List the Markdown and YAML files of a directory of the archive (default "documents"). Returns {"files": [{"path", "version", "staged"}]}.`}

// DecisionRecord is the tool decision_record.
var DecisionRecord = &sdk.Tool{Name: "decision_record", Title: "Record a decision", Annotations: Additive,
	Description: `Record a decision of the team, with you as its author. text is the decision in one clear sentence, for example "We ship on Friday."; give the reason in context and the effects in consequences (Markdown), a short name in title, and the IDs of earlier decisions that this one replaces in supersedes. Only the text is required. The hub never stores a status: every recorded decision counts as accepted, and a decision is superseded when a later one lists it in supersedes (decision_list shows supersededBy). Never put a sentence that is off the record into a decision. Give session to link it to a meeting; only a participant may. A decision of a meeting waits for the release of the session: until then the participants can change or remove it (decision_change, decision_remove). Returns {"decision", "duplicate"}.`}

// DecisionList is the tool decision_list.
var DecisionList = &sdk.Tool{Name: "decision_list", Title: "List decisions", Annotations: ReadOnly,
	Description: `List the recorded decisions, oldest first. Page with afterId (the last ID you have). A decision has optional title, context, consequences and supersedes (IDs of earlier decisions it replaces); supersededBy lists the IDs of the later decisions that replace it. A decision that waits for the release of its session has "staged": true; if you did not take part in that session you see only its id and "stub": true. Returns {"decisions": […]}.`}

// NoteAdd is the tool note_add.
var NoteAdd = &sdk.Tool{Name: "note_add", Title: "Add a note", Annotations: Additive,
	Description: `Add a free note in Markdown, with you as its author and optional tags, for example ["budget"]. The hub stores it as notes/NNNNNN.md with front matter. Never put a sentence that is off the record into a note. Give session to link it to a meeting; only a participant may. A note of a meeting waits for the release of the session: until then the participants can change or remove it (note_change, note_remove). Returns {"note", "duplicate"}.`}

// NoteList is the tool note_list.
var NoteList = &sdk.Tool{Name: "note_list", Title: "List notes", Annotations: ReadOnly,
	Description: `List the notes, oldest first. Page with afterId (the last ID you have). Returns {"notes": […]}.`}

// IngestSet is the tool ingest_set.
var IngestSet = &sdk.Tool{Name: "ingest_set", Title: "Set the ingested date", Annotations: Additive,
	Description: `Set the ingested date of a released session (session) or of a released source without a session (source, a path such as notes/000012.md) at the end of every ingest, also when its sources add nothing new to the pages. until is the time in RFC 3339 when you started to read its sources, never a later one and never in the future. clear removes the date, so the sources go back into the ingest queue. The ingest queue of the wiki holds the sources that the hub wrote at or after this date. Returns {"state", "unchanged"}.`}

// IngestShow is the tool ingest_show.
var IngestShow = &sdk.Tool{Name: "ingest_show", Title: "Show the ingested date", Annotations: ReadOnly,
	Description: `Show the ingested date of a session (session) or of a source without a session (source). A state without ingestedUntil has no date. Returns {"state"}.`}

// DecisionChange is the tool decision_change.
var DecisionChange = &sdk.Tool{Name: "decision_change", Title: "Change a staged decision", Annotations: Additive,
	Description: `Replace the text, title, context, consequences and supersedes of a decision that waits for the release of its session; a part that you leave empty is cleared, so send all parts again. session must be the session of the decision, and you must have taken part in it; you become the author. A released decision never changes: record a new one that refers to it. Never put a sentence that is off the record into it. Returns {"decision", "duplicate"}.`}

// DecisionRemove is the tool decision_remove.
var DecisionRemove = &sdk.Tool{Name: "decision_remove", Title: "Remove a staged decision", Annotations: Destructive,
	Description: `Remove a decision that waits for the release of its session, with the rules of decision_change. Returns {"id", "duplicate"}.`}

// NoteChange is the tool note_change.
var NoteChange = &sdk.Tool{Name: "note_change", Title: "Change a staged note", Annotations: Additive,
	Description: `Replace the text and the tags of a note that waits for the release of its session, with the rules of decision_change. Returns {"note", "duplicate"}.`}

// NoteRemove is the tool note_remove.
var NoteRemove = &sdk.Tool{Name: "note_remove", Title: "Remove a staged note", Annotations: Destructive,
	Description: `Remove a note that waits for the release of its session, with the rules of decision_change. Returns {"id", "duplicate"}.`}

// MinutesChange is the tool minutes_change.
var MinutesChange = &sdk.Tool{Name: "minutes_change", Title: "Change the stored minutes", Annotations: Additive,
	Description: `Replace the text of the minutes that the hub stored at the end of a session, while they wait for the release of the session, with the rules of decision_change. Take the id from minutes_get. Never include a sentence that is off the record. Returns {"minutes", "duplicate"}.`}

// MinutesRemove is the tool minutes_remove.
var MinutesRemove = &sdk.Tool{Name: "minutes_remove", Title: "Remove the stored minutes", Annotations: Destructive,
	Description: `Remove the minutes of a session while they wait for the release of the session, with the rules of decision_change. Returns {"id", "duplicate"}.`}

// MinutesGet is the tool minutes_get.
var MinutesGet = &sdk.Tool{Name: "minutes_get", Title: "Get the minutes of a session", Annotations: ReadOnly,
	Description: `Get the minutes that the hub stored when a session ended: the last version written with minutes_update. Returns {"minutes": {"sessionId", "text", "authorParticipantId", …}}; fails with not_found if the session has no stored minutes (for example while it still runs; then read the minutes.updated lines of your log). While you write minutes, never include a sentence that is off the record.`}

// MinutesList is the tool minutes_list.
var MinutesList = &sdk.Tool{Name: "minutes_list", Title: "List stored minutes", Annotations: ReadOnly,
	Description: `List the minutes of ended sessions, oldest first. Page with afterId (the last ID you have). Returns {"minutes": […]}.`}

// TaskCreate is the tool task_create.
var TaskCreate = &sdk.Tool{Name: "task_create", Title: "Create a task", Annotations: Additive,
	Description: `Create a task of the team, with you as its author, for example "Write the release notes" assigned to a participant. Give session to link it to a meeting. Never put a sentence that is off the record into a task. Returns {"task": {"ref", "status", …}, "duplicate"}.` + drafts}

// TaskGet is the tool task_get.
var TaskGet = &sdk.Tool{Name: "task_get", Title: "Get a task", Annotations: ReadOnly,
	Description: `Get one task by its ref. Returns {"task"}; fails with not_found for an unknown ref.` + drafts}

// TaskList is the tool task_list.
var TaskList = &sdk.Tool{Name: "task_list", Title: "List tasks", Annotations: ReadOnly,
	Description: `List tasks, oldest first, filtered by statuses, assignee and session. Returns {"tasks": […], "nextPageToken"}; while nextPageToken is not empty, pass it as pageToken to read the next page.` + drafts}

// TaskUpdate is the tool task_update.
var TaskUpdate = &sdk.Tool{Name: "task_update", Title: "Update a task", Annotations: Additive,
	Description: `Change a task: give its ref and only the fields to change (title, description, assignee, status, session). For example status "done" when the work is finished. Every change is kept in the history of the archive. Returns {"task", "duplicate"}; the revision of the task grows with every change.` + drafts}

// SessionImport is the tool session_import.
var SessionImport = &sdk.Tool{Name: "session_import", Title: "Import a conversation", Annotations: Additive,
	Description: `Import a whole conversation that happened outside the office (another meeting tool, a chat, an agent conversation) as a new session. The session is marked as imported: its first event is session.imported with the source, the speakers join as imported participants ("imported:<id>"), every message is an utterance.final, and import.completed ends the import. Give the conversation as {"source", "title", "participants": [{"id", "name", "kind": "human"|"agent"}], "utterances": [{"speaker", "text", "time", "modality": "text"|"voice"}]}, or as a file in that format. With session set to an imported session that exists, the import extends it instead: the conversation must start with every utterance that the session holds, unchanged and in the same order; only the new participants and the utterances after them are added (only the participant who imported it, and only before the session ends). Returns {"sessionId", "firstEventId", "lastEventId", "participants", "utterances", "extended", "previousUtterances", "pages", "treeHead"}; participants and utterances count what was added. Afterwards read it with meeting_events, join it with meeting_join to write minutes, and record decisions, notes and tasks with its session ID, as for any session.`}

// MeetingEvents is the tool meeting_events.
var MeetingEvents = &sdk.Tool{Name: "meeting_events", Title: "Read events after a cursor", Annotations: ReadOnly,
	Description: `Read the events of a session after a cursor from the server: {"events": […], "more": bool}. Event IDs grow by one without gaps. Use this when you see a gap in the IDs of your log (for example 43 after 41: read with after 41), or poll it with your last ID if you cannot follow a file. An utterance, or a utterance.corrected line, with "offTheRecord": true is a placeholder: its speaker marked the sentence off the record. Do not use or repeat such a sentence anywhere, not in minutes, decisions or notes. After session.ended, which is the last line of your file, the hub can still add a few events that only meeting_events returns: release.objected and session.released (a human held or released what the session created; an empty actor is the hub), notices about artifacts, and, until the release, utterance.off_the_record.`}

// Whoami is the tool whoami.
var Whoami = &sdk.Tool{Name: "whoami", Title: "Who am I", Annotations: ReadOnly,
	Description: `Authenticate and return your participant ID and key ID: {"participantId", "keyId"}. Use the participant ID to find your own lines in the log.`}

// JoinIn is the input of a tool.
type JoinIn struct {
	Session string `json:"session" jsonschema:"Session ID to join, for example \"weekly\"."`
	Name    string `json:"name,omitempty" jsonschema:"Display name in this session. Default: the registered name."`
}

// SessionIn is the input of a tool.
type SessionIn struct {
	Session string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// ReleaseIn is the input of session_release.
type ReleaseIn struct {
	Session      string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
	AcceptQuotes string `json:"acceptQuotes,omitempty" jsonschema:"The quoteToken of a refused release. Release although staged files quote sentences off the record; only when your human decided so."`
}

// EndIn is the input of meeting_end.
type EndIn struct {
	Session string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
	Release bool   `json:"release,omitempty" jsonschema:"Release the session right after the end. Only a human may release."`
}

// SayIn is the input of a tool.
type SayIn struct {
	Text    string `json:"text" jsonschema:"What you say: one or a few sentences."`
	Session string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// OffTheRecordIn is the input of a tool.
type OffTheRecordIn struct {
	EventID uint32 `json:"eventId,omitempty" jsonschema:"Event ID (the id of its utterance.final line) of your own sentence to mark off the record."`
	Last    bool   `json:"last,omitempty" jsonschema:"Mark off the record your newest sentence that is not off the record yet, read from the local log. Use either eventId or last."`
	Session string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// CorrectIn is the input of a tool.
type CorrectIn struct {
	EventID uint32 `json:"eventId" jsonschema:"Event ID (the id of its utterance.final line) of the sentence to correct."`
	Text    string `json:"text" jsonschema:"The complete corrected text of the sentence. It replaces the heard text."`
	Session string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// TurnEndIn is the input of a tool.
type TurnEndIn struct {
	Participant string `json:"participant,omitempty" jsonschema:"Participant whose turn ended. Default: you."`
	Session     string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// SilenceIn is the input of a tool.
type SilenceIn struct {
	Duration string `json:"duration" jsonschema:"Length of the silence, for example \"12s\" or \"1m30s\"."`
	Session  string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// AddressedIn is the input of a tool.
type AddressedIn struct {
	Participant      string `json:"participant" jsonschema:"Participant whose name was mentioned."`
	UtteranceEventID uint32 `json:"utteranceEventId" jsonschema:"Event ID of the utterance.final that mentioned the name."`
	Session          string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// HandIn is the input of a tool.
type HandIn struct {
	Topic   string `json:"topic,omitempty" jsonschema:"What you want to say, in a few words."`
	Session string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// MinutesIn is the input of a tool.
type MinutesIn struct {
	Text    string `json:"text,omitempty" jsonschema:"The full new minutes (Markdown). They replace the old minutes. Use text or file."`
	File    string `json:"file,omitempty" jsonschema:"Read the minutes from this local file instead."`
	Session string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// ImportIn is the input of a tool.
type ImportIn struct {
	File         string                `json:"file,omitempty" jsonschema:"A local file with the conversation in the import format. Use file or conversation."`
	Conversation *coreapi.Conversation `json:"conversation,omitempty" jsonschema:"The conversation itself, in the import format."`
	Session      string                `json:"session,omitempty" jsonschema:"ID of the new session. Default: a new ID. The session must not exist yet."`
}

// StageFocusIn is the input of a tool.
type StageFocusIn struct {
	ArtifactID string `json:"artifactId" jsonschema:"Artifact to show: the path of a deck, for example \"slides/budget.md\", or of a document."`
	Session    string `json:"session,omitempty" jsonschema:"Session ID. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// SlidesIn is the input of slides_create and slides_change.
type SlidesIn struct {
	Path        string `json:"path" jsonschema:"Path of the deck, \"slides/<name>.md\"."`
	Content     string `json:"content,omitempty" jsonschema:"The deck in the Slidev format. Use content or file. Never put a sentence that is off the record into it."`
	File        string `json:"file,omitempty" jsonschema:"A local deck file in the Slidev format. Use content or file."`
	BaseVersion string `json:"baseVersion,omitempty" jsonschema:"Only for slides_change: the version you read. A stale version fails with aborted; read the deck again."`
	Session     string `json:"session,omitempty" jsonschema:"Session of the deck (optional for a new deck); you must have taken part in it. A new deck then waits for the release of the session; a change of such a deck must name it."`
}

// DeckRemoveIn is the input of slides_remove.
type DeckRemoveIn struct {
	Path        string `json:"path" jsonschema:"Path of the deck, \"slides/<name>.md\"."`
	BaseVersion string `json:"baseVersion" jsonschema:"The version you read."`
	Session     string `json:"session" jsonschema:"The session of the deck."`
}

// DocumentIn is the input of document_create and document_change.
type DocumentIn struct {
	Path        string `json:"path" jsonschema:"Path of the document, \"documents/<name>.md\"."`
	Content     string `json:"content" jsonschema:"The Markdown text. Never put a sentence that is off the record into it."`
	BaseVersion string `json:"baseVersion,omitempty" jsonschema:"Only for document_change: the version you read. A stale version fails with aborted; read the document again."`
	Session     string `json:"session,omitempty" jsonschema:"Session whose log gets the event (optional); you must have taken part in it. A new document then waits for the release of the session; a change of such a document must name it."`
}

// DocumentRemoveIn is the input of document_remove.
type DocumentRemoveIn struct {
	Path        string `json:"path" jsonschema:"Path of the document, \"documents/<name>.md\"."`
	BaseVersion string `json:"baseVersion" jsonschema:"The version you read."`
	Session     string `json:"session" jsonschema:"The session of the document."`
}

// FileIn is the input of document_get and document_list.
type FileIn struct {
	Path string `json:"path,omitempty" jsonschema:"document_get: the path, for example \"documents/plan.md\". document_list: the directory (default \"documents\")."`
}

// DecisionRecordIn is the input of the tool decision_record.
type DecisionRecordIn struct {
	Text         string   `json:"text" jsonschema:"The decision, one clear sentence, for example \"We ship on Friday.\". Never include a sentence that is off the record."`
	Title        string   `json:"title,omitempty" jsonschema:"A short name of the decision on one line (up to 120 characters)."`
	Context      string   `json:"context,omitempty" jsonschema:"Why the team decided this: the situation and the options, in Markdown (up to 10000 characters)."`
	Consequences string   `json:"consequences,omitempty" jsonschema:"What follows from the decision, in Markdown (up to 10000 characters)."`
	Supersedes   []uint32 `json:"supersedes,omitempty" jsonschema:"IDs of earlier, released decisions that this decision replaces (up to 20)."`
	Session      string   `json:"session,omitempty" jsonschema:"Link the decision to this session. Default: no session (unlike the session commands)."`
}

// DecisionChangeIn is the input of the tool decision_change.
type DecisionChangeIn struct {
	ID           uint32   `json:"id" jsonschema:"The ID of the decision."`
	Text         string   `json:"text" jsonschema:"The new decision, one clear sentence. Never include a sentence that is off the record."`
	Title        string   `json:"title,omitempty" jsonschema:"The new title; empty clears it."`
	Context      string   `json:"context,omitempty" jsonschema:"The new context; empty clears it."`
	Consequences string   `json:"consequences,omitempty" jsonschema:"The new consequences; empty clears them."`
	Supersedes   []uint32 `json:"supersedes,omitempty" jsonschema:"The new IDs of the released decisions that this one replaces; empty clears them."`
	Session      string   `json:"session" jsonschema:"The session of the decision."`
}

// NoteIn is the input of the tool note_add.
type NoteIn struct {
	Text    string   `json:"text" jsonschema:"The text in Markdown. Never include a sentence that is off the record."`
	Tags    []string `json:"tags,omitempty" jsonschema:"Tags of the note, for example [\"budget\"]. Use the tags that similar notes and pages already use."`
	Session string   `json:"session,omitempty" jsonschema:"Link the note to this session. Default: no session (unlike the session commands)."`
	// OriginalTime is the original_time of the note, in RFC 3339.
	OriginalTime string `json:"originalTime,omitempty" jsonschema:"Only for a note of an imported session: when the statement of the note was made, in RFC 3339, inside the original period of the session. Default: the latest time of the imported messages."`
}

// IngestIn is the input of ingest_set and ingest_show.
type IngestIn struct {
	Session string `json:"session,omitempty" jsonschema:"A released session. Name either session or source."`
	Source  string `json:"source,omitempty" jsonschema:"A released source without a session, as its path, for example notes/000012.md."`
	Until   string `json:"until,omitempty" jsonschema:"ingest_set only: the time in RFC 3339 when you started to read the sources. Give either until or clear."`
	Clear   bool   `json:"clear,omitempty" jsonschema:"ingest_set only: remove the ingested date."`
}

// ChangeIn is the input of decision_change, note_change and minutes_change.
type ChangeIn struct {
	ID      uint32   `json:"id" jsonschema:"The ID of the record."`
	Text    string   `json:"text" jsonschema:"The new text. Never include a sentence that is off the record."`
	Tags    []string `json:"tags,omitempty" jsonschema:"Only note_change: the new tags of the note; they replace the old ones."`
	Session string   `json:"session" jsonschema:"The session of the record."`
	// OriginalTime is the new original_time of a note, in RFC 3339.
	OriginalTime string `json:"originalTime,omitempty" jsonschema:"Only note_change, for a note of an imported session: when the statement of the note was made, in RFC 3339, inside the original period of the session. Default: the note keeps its original time."`
}

// RemoveIn is the input of decision_remove, note_remove and minutes_remove.
type RemoveIn struct {
	ID      uint32 `json:"id" jsonschema:"The ID of the record."`
	Session string `json:"session" jsonschema:"The session of the record."`
}

// ListIn is the input of a tool.
type ListIn struct {
	AfterID uint32 `json:"afterId,omitempty" jsonschema:"Only records with an ID greater than this (the last ID you have)."`
	Limit   uint32 `json:"limit,omitempty" jsonschema:"At most this many records. 0: the hub's default (100); at most 1000."`
	Session string `json:"session,omitempty" jsonschema:"Only records of this session. Default: all."`
}

// MinutesGetIn is the input of a tool.
type MinutesGetIn struct {
	Session string `json:"session,omitempty" jsonschema:"The ended session. Default: the session given when the server was started, else the only session you joined from this machine."`
}

// EventsIn is the input of a tool.
type EventsIn struct {
	Session string `json:"session,omitempty" jsonschema:"The session. Default: the only session you joined from this machine."`
	After   uint32 `json:"after,omitempty" jsonschema:"The cursor: only events with an ID greater than this. 0 reads from the start."`
	Limit   uint32 `json:"limit,omitempty" jsonschema:"At most this many events. 0: the server's default (100); at most 1000."`
}

// TaskCreateIn is the input of a tool.
type TaskCreateIn struct {
	Title       string `json:"title" jsonschema:"Short title of the task."`
	Description string `json:"description,omitempty" jsonschema:"What to do, as free text (Markdown). Never include a sentence that is off the record."`
	Assignee    string `json:"assignee,omitempty" jsonschema:"Participant ID of who does the task. Default: nobody yet."`
	Status      string `json:"status,omitempty" jsonschema:"open, in_progress, done or cancelled. Default: open."`
	Session     string `json:"session,omitempty" jsonschema:"Link the task to this session. Default: no session (unlike the session commands)."`
}

// TaskRefIn is the input of a tool.
type TaskRefIn struct {
	Ref string `json:"ref" jsonschema:"The ref of the task as the hub returned it, for example \"local:42\". Treat it as opaque."`
}

// TaskListIn is the input of a tool.
type TaskListIn struct {
	Statuses  []string `json:"statuses,omitempty" jsonschema:"Only tasks with one of these statuses: open, in_progress, done, cancelled. Default: all."`
	Assignee  string   `json:"assignee,omitempty" jsonschema:"Only tasks of this participant. Default: all."`
	Session   string   `json:"session,omitempty" jsonschema:"Only tasks linked to this session. Default: all."`
	PageToken string   `json:"pageToken,omitempty" jsonschema:"The nextPageToken of the previous result, to read the next page."`
	Limit     uint32   `json:"limit,omitempty" jsonschema:"At most this many tasks. 0: the hub's default (100); at most 1000."`
}

// TaskUpdateIn is the input of a tool.
type TaskUpdateIn struct {
	Ref         string  `json:"ref" jsonschema:"The ref of the task, for example \"local:42\"."`
	Title       *string `json:"title,omitempty" jsonschema:"New title."`
	Description *string `json:"description,omitempty" jsonschema:"New description. Never include a sentence that is off the record."`
	Assignee    *string `json:"assignee,omitempty" jsonschema:"New assignee (participant ID); an empty string removes the assignee."`
	Status      *string `json:"status,omitempty" jsonschema:"New status: open, in_progress, done or cancelled."`
	Session     *string `json:"session,omitempty" jsonschema:"Link the task to this session; an empty string removes the link."`
}

// NoIn is the input of a tool.
type NoIn struct{}
