package check

// The ingest state (dec-ingest-state) is the ingested date of a released session, or of a source
// without a session. It is no record and no source: the hub changes it in place, and its target is
// its identity. It is a YAML file:
//
//	schema: office.ingest.v1
//	session_id: weekly-2026-12-08        # or source: notes/000012.md
//	ingested_until: 2026-12-08T10:00:00Z
//
// Its path follows from the target: IngestDir/sessions/<name>.yaml for a session, where <name> is
// the session ID when it is safe as a file name and otherwise "=" plus its base64url form without
// padding (the rule of the archive names of sessions), and IngestDir/<path of the source without
// its ending>.yaml for a source. A cleared date has no file. No push may write or change such a
// file (NoPush): the hub vouches for its author, its time and the release check.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
)

// SchemaIngest is the schema of the ingest state.
const SchemaIngest = "office.ingest.v1"

// IngestDir is the directory of the ingest states in the archive.
const IngestDir = "ingest"

// The fields of an ingest state.
const (
	IngestSessionKey = "session_id"
	IngestSourceKey  = "source"
	IngestUntilKey   = "ingested_until"
)

// ingestSessionsDir is the directory of the ingest states of sessions, below IngestDir.
const ingestSessionsDir = "sessions"

// safeName is a session ID that is safe as a file name.
var safeName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}$`)

// IngestSessionPath returns the path of the ingest state of a session.
func IngestSessionPath(sessionID string) string {
	name := sessionID
	if !safeName.MatchString(sessionID) {
		name = "=" + base64.RawURLEncoding.EncodeToString([]byte(sessionID))
	}
	return path.Join(IngestDir, ingestSessionsDir, name+".yaml")
}

// IngestSourcePath returns the path of the ingest state of a source, or "" when source is not the
// path of a record (a decision, minutes or a note).
func IngestSourcePath(source string) string {
	if !IsRecordPath(source) {
		return ""
	}
	return path.Join(IngestDir, strings.TrimSuffix(source, path.Ext(source))+".yaml")
}

// IsRecordPath reports whether p is the path of a record of some type and ID, for example
// "notes/000012.md".
func IsRecordPath(p string) bool {
	for _, t := range types {
		if t.isRecordPath(p) && path.Clean(p) == p {
			return true
		}
	}
	return false
}

// IngestState is what an ingest state file holds.
type IngestState struct {
	SessionID string
	Source    string
	Until     time.Time
}

// ParseIngest reads an ingest state file. ok is false when the content is not a valid ingest
// state; the reasons say why.
func ParseIngest(content []byte) (IngestState, []string) {
	v, reason := recordType{ext: ".yaml"}.fields(content)
	if reason != "" {
		return IngestState{}, []string{reason}
	}
	var reasons []string
	if got, _ := v[SchemaKey].(string); got != SchemaIngest {
		reasons = append(reasons, fmt.Sprintf("the field %s must be %q", SchemaKey, SchemaIngest))
	}
	var st IngestState
	session, hasSession := v[IngestSessionKey]
	source, hasSource := v[IngestSourceKey]
	switch {
	case hasSession == hasSource:
		reasons = append(reasons, fmt.Sprintf("an ingest state names exactly one of %s and %s", IngestSessionKey, IngestSourceKey))
	case hasSession:
		s, ok := session.(string)
		if !ok || strings.TrimSpace(s) == "" {
			reasons = append(reasons, IngestSessionKey+" must be a session ID")
		}
		st.SessionID = s
	default:
		s, ok := source.(string)
		if !ok || !IsRecordPath(s) {
			reasons = append(reasons, IngestSourceKey+" must be the path of a decision, minutes or a note, for example notes/000012.md")
		}
		st.Source = s
	}
	switch u := v[IngestUntilKey].(type) {
	case time.Time:
		st.Until = u.UTC()
	case string:
		t, err := time.Parse(time.RFC3339Nano, u)
		if err != nil {
			reasons = append(reasons, IngestUntilKey+" must be a time in RFC 3339, for example 2026-12-08T10:00:00Z")
		}
		st.Until = t.UTC()
	case nil:
		reasons = append(reasons, IngestUntilKey+" is missing")
	default:
		reasons = append(reasons, IngestUntilKey+" must be a time in RFC 3339, for example 2026-12-08T10:00:00Z")
	}
	return st, reasons
}

// Path returns the path of the ingest state file of the state.
func (st IngestState) Path() string {
	if st.SessionID != "" {
		return IngestSessionPath(st.SessionID)
	}
	return IngestSourcePath(st.Source)
}

// MarshalIngest returns the content of the ingest state file of the state.
func MarshalIngest(st IngestState) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", SchemaKey, SchemaIngest)
	if st.SessionID != "" {
		fmt.Fprintf(&b, "%s: %s\n", IngestSessionKey, quote(st.SessionID))
	} else {
		fmt.Fprintf(&b, "%s: %s\n", IngestSourceKey, quote(st.Source))
	}
	fmt.Fprintf(&b, "%s: %s\n", IngestUntilKey, st.Until.UTC().Format(time.RFC3339Nano))
	return []byte(b.String())
}

// quote writes a string as a YAML double-quoted scalar: a JSON string is one.
func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// validateIngest checks an ingest state file at filePath.
func validateIngest(filePath string, content []byte) []string {
	if path.Ext(filePath) != ".yaml" {
		return []string{fmt.Sprintf("a file of the schema %s must have the ending .yaml", SchemaIngest)}
	}
	st, reasons := ParseIngest(content)
	if len(reasons) > 0 {
		return reasons
	}
	if want := st.Path(); path.Clean(filePath) != want {
		return []string{fmt.Sprintf("the ingest state of this target belongs in %s", want)}
	}
	return nil
}
