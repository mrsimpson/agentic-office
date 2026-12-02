package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/logfile"
)

// This file holds what the CLI (--json) and the MCP server share in their output and input, so
// that both have the same shapes (dec-cli-and-mcp).

// EventJSON returns the event as in the local log: its canonical, compact JSON.
func EventJSON(ev *sessionstreamv1.Event) json.RawMessage {
	line, err := logfile.MarshalLine(ev)
	if err != nil {
		return json.RawMessage("null")
	}
	return json.RawMessage(bytes.TrimRight(line, "\n"))
}

// MessageJSON returns the canonical, compact JSON form of a message (camelCase field names).
func MessageJSON(m proto.Message) json.RawMessage {
	raw, err := protojson.Marshal(m)
	if err != nil {
		return json.RawMessage("null")
	}
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return json.RawMessage("null")
	}
	return json.RawMessage(b.Bytes())
}

// ResultJSON is the output of a session command: {"event": …, "duplicate": …}.
func ResultJSON(res *sessioncommandsv1.CommandResult) map[string]any {
	return map[string]any{"event": EventJSON(res.GetEvent()), "duplicate": res.GetDuplicate()}
}

// ReleaseStatusJSON is the release status of a session: {"state": "open"|"waiting"|"held"|"released",
// "deadline": RFC 3339 time, only while waiting}.
func ReleaseStatusJSON(rs *sessioncommandsv1.ReleaseStatus) map[string]any {
	out := map[string]any{"state": releaseStateName(rs.GetState())}
	if d := rs.GetDeadline(); d != nil {
		out["deadline"] = d.AsTime().UTC().Format(time.RFC3339)
	}
	return out
}

func releaseStateName(s sessioncommandsv1.ReleaseState) string {
	switch s {
	case sessioncommandsv1.ReleaseState_RELEASE_STATE_OPEN:
		return "open"
	case sessioncommandsv1.ReleaseState_RELEASE_STATE_WAITING:
		return "waiting"
	case sessioncommandsv1.ReleaseState_RELEASE_STATE_HELD:
		return "held"
	case sessioncommandsv1.ReleaseState_RELEASE_STATE_RELEASED:
		return "released"
	}
	return "unknown"
}

// EndJSON is the output of the end of a session: {"event", "duplicate", "release": the release
// status (ReleaseStatusJSON)}.
func EndJSON(res *sessioncommandsv1.EndSessionResponse) map[string]any {
	out := ResultJSON(res.GetResult())
	out["release"] = ReleaseStatusJSON(res.GetRelease())
	return out
}

// ReleaseJSON is the output of a release: {"event", "duplicate", "quotes": [{"path", "line",
// "utteranceEventId"}]}. A quote is a place where a staged file quotes a sentence off the record
// word for word, here one that the release accepted.
func ReleaseJSON(res *sessioncommandsv1.ReleaseSessionResponse) map[string]any {
	out := ResultJSON(res.GetResult())
	out["quotes"] = quotesJSON(res.GetQuotes())
	return out
}

func quotesJSON(qs []*sessioncommandsv1.Quote) []map[string]any {
	quotes := []map[string]any{}
	for _, q := range qs {
		quotes = append(quotes, map[string]any{"path": q.GetPath(), "line": q.GetLine(), "utteranceEventId": q.GetUtteranceEventId()})
	}
	return quotes
}

// RefusalOf returns the places and the quote token of a release that the hub refused because
// staged files quote sentences off the record, or nil when err is no such refusal.
func RefusalOf(err error) *sessioncommandsv1.QuoteRefusal { return sessioncommandsv1.RefusalOf(err) }

// ErrorDetailJSON returns the fields that the error object of err adds to "code" and "message":
// for a release refused because of quotes, "quotes": [{"path", "line", "utteranceEventId"}] and
// "quoteToken", the token that releases anyway. For other errors it returns nil.
func ErrorDetailJSON(err error) map[string]any {
	r := RefusalOf(err)
	if r == nil {
		return nil
	}
	return map[string]any{"quotes": quotesJSON(r.GetQuotes()), "quoteToken": r.GetQuoteToken()}
}

// RefusalText tells a human why the hub refused a release and how to release anyway.
func RefusalText(sessionID string, r *sessioncommandsv1.QuoteRefusal) string {
	var b strings.Builder
	b.WriteString("The release is refused: staged files quote sentences that are off the record, word for word.\n")
	for _, q := range r.GetQuotes() {
		fmt.Fprintf(&b, "  %s\n", QuoteLine(q))
	}
	fmt.Fprintf(&b, "Correct these files, or release anyway with:\n  office session release %s --accept-quotes %s\n", sessionID, r.GetQuoteToken())
	return b.String()
}

// ReleaseHint tells the humans of an ended session how its release goes on, in plain words.
func ReleaseHint(sessionID string, rs *sessioncommandsv1.ReleaseStatus) string {
	switch rs.GetState() {
	case sessioncommandsv1.ReleaseState_RELEASE_STATE_RELEASED:
		return "The session is released: what it staged is in the artifact repository of the tenant."
	case sessioncommandsv1.ReleaseState_RELEASE_STATE_HELD:
		return fmt.Sprintf("The session is held. A human who took part releases it with \"office session release %s\".", sessionID)
	case sessioncommandsv1.ReleaseState_RELEASE_STATE_WAITING:
		when := "the end of the grace period"
		if d := rs.GetDeadline(); d != nil {
			when = d.AsTime().UTC().Format("2006-01-02 15:04 UTC")
		}
		return fmt.Sprintf("What the session staged waits for its release until %s. Every human who took part can "+
			"release it now with \"office session release %s\", or hold it with \"office session hold %s\".", when, sessionID, sessionID)
	}
	return ""
}

// QuoteLine describes a quote of a sentence off the record for a human.
func QuoteLine(q *sessioncommandsv1.Quote) string {
	return fmt.Sprintf("%s:%d quotes the sentence off the record of event %d word for word", q.GetPath(), q.GetLine(), q.GetUtteranceEventId())
}

// ErrBadInput marks input that a caller must fix (a usage error).
var ErrBadInput = errors.New("bad input")

// ErrNothingOffTheRecord means that the local log has no own sentence that can be off the record.
var ErrNothingOffTheRecord = errors.New("the local log has no own sentence to mark off the record")
