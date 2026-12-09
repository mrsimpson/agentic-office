package records

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/mrsimpson/agentic-office/hub/archive/storage"
	"github.com/mrsimpson/agentic-office/hub/records/check"
	ingestv1 "github.com/mrsimpson/agentic-office/hub/records/ingest/api"
	"github.com/mrsimpson/agentic-office/hub/records/ingest/api/ingestv1connect"
	"github.com/mrsimpson/agentic-office/hub/session/release"
)

var _ ingestv1connect.IngestServiceHandler = (*Service)(nil)

// errNoReleasedTarget is the one answer for a session that is not released, a session that does
// not exist and a path that names no released source, so that it tells nothing about a session
// that the caller may not read (concept-multi-tenancy).
func errNoReleasedTarget() error {
	return connect.NewError(connect.CodeFailedPrecondition,
		"the target is not released, or it does not exist: only a released session or a released source without a session has an ingested date")
}

// ingestTarget checks the target of a request and returns its ingest state without a date.
func ingestTarget(sessionID, source string) (check.IngestState, error) {
	switch {
	case sessionID != "" && source != "":
		return check.IngestState{}, invalid("name either session_id or source, not both")
	case sessionID != "":
		return check.IngestState{SessionID: sessionID}, nil
	case source == "":
		return check.IngestState{}, invalid("session_id or source is required")
	case !check.IsRecordPath(source):
		return check.IngestState{}, invalid(fmt.Sprintf("source %q is not the path of a decision, minutes or a note, for example notes/000012.md", source))
	}
	return check.IngestState{Source: source}, nil
}

// SetIngestedDate implements if-ingest-api (dec-ingest-state).
func (s *Service) SetIngestedDate(ctx context.Context, req *ingestv1.SetIngestedDateRequest) (*ingestv1.SetIngestedDateResponse, error) {
	st, err := ingestTarget(req.GetSessionId(), req.GetSource())
	if err != nil {
		return nil, err
	}
	if req.GetAuthorParticipantId() == "" {
		return nil, invalid("author_participant_id is required")
	}
	c, _, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetAuthorParticipantId() != c.ParticipantID {
		return nil, connect.NewError(connect.CodePermissionDenied, "author_participant_id must be the participant of the access token")
	}
	if u := req.GetIngestedUntil(); u != nil {
		if err := u.CheckValid(); err != nil {
			return nil, invalid("ingested_until is not a valid time")
		}
		st.Until = u.AsTime().UTC()
		if st.Until.After(time.Now()) {
			return nil, invalid("ingested_until lies in the future: name the time up to which you read the sources")
		}
	}
	if err := s.checkIngestTarget(ctx, st); err != nil {
		return nil, err
	}
	p := st.Path()
	current, err := s.readIngest(ctx, p)
	if err != nil {
		return nil, err
	}
	res := &ingestv1.SetIngestedDateResponse{State: ingestStateOf(st)}
	if current.Until.Equal(st.Until) {
		res.Unchanged = true
		return res, nil
	}
	file := storage.File{Path: p, Remove: st.Until.IsZero()}
	msg := "Ingest state: " + targetName(st) + " has no ingested date"
	if !st.Until.IsZero() {
		file.Data = check.MarshalIngest(st)
		if reasons := check.Validate(check.SchemaIngest, p, file.Data); len(reasons) > 0 {
			return nil, connect.NewError(connect.CodeInternal, "records: the ingest state is not valid: "+reasons[0])
		}
		msg = "Ingest state: " + targetName(st) + " ingested until " + st.Until.Format(time.RFC3339)
	}
	// No base: when two callers set the same target, the later call wins (dec-ingest-state).
	if _, err := s.opts.Archive.Commit(ctx, storage.Change{Message: msg, Author: storageAuthor(c.ParticipantID, c.DisplayName),
		Files: []storage.File{file}}); err != nil {
		return nil, connect.NewError(connect.CodeInternal, "write the ingest state: "+err.Error())
	}
	return res, nil
}

// GetIngestState implements if-ingest-api.
func (s *Service) GetIngestState(ctx context.Context, req *ingestv1.GetIngestStateRequest) (*ingestv1.GetIngestStateResponse, error) {
	st, err := ingestTarget(req.GetSessionId(), req.GetSource())
	if err != nil {
		return nil, err
	}
	if _, _, err := caller(ctx); err != nil {
		return nil, err
	}
	current, err := s.readIngest(ctx, st.Path())
	if err != nil {
		return nil, err
	}
	st.Until = current.Until
	return &ingestv1.GetIngestStateResponse{State: ingestStateOf(st)}, nil
}

// checkIngestTarget checks that the target is released: a session whose release status is
// released, or a released source that names no session.
func (s *Service) checkIngestTarget(ctx context.Context, st check.IngestState) error {
	if st.SessionID != "" {
		if s.sessions == nil {
			return connect.NewError(connect.CodeInternal, "records: no release status of the sessions")
		}
		state, err := s.sessions.State(ctx, st.SessionID)
		if errors.Is(err, release.ErrNoSession) {
			return errNoReleasedTarget()
		}
		if err != nil {
			return connect.NewError(connect.CodeInternal, "ask the meeting session: "+err.Error())
		}
		if state.Status != release.Released {
			return errNoReleasedTarget()
		}
		return nil
	}
	for _, c := range []interface {
		releasedSession(string) (string, bool)
	}{s.decisions, s.minutes, s.notes} {
		session, ok := c.releasedSession(st.Source)
		if !ok {
			continue
		}
		if session != "" {
			return invalid(fmt.Sprintf("the source belongs to session %s: set the ingested date of the session", session))
		}
		return nil
	}
	return errNoReleasedTarget()
}

// readIngest reads the ingest state at p from the artifact repository. A missing file is a state
// without a date. A file that is not valid, which only a push that bypassed the hook can bring,
// counts as no date.
func (s *Service) readIngest(ctx context.Context, p string) (check.IngestState, error) {
	files, err := s.opts.Archive.Read(ctx, p)
	if err != nil {
		return check.IngestState{}, connect.NewError(connect.CodeInternal, "read the ingest state: "+err.Error())
	}
	for _, f := range files {
		if f.Path != p {
			continue
		}
		if len(check.Validate(check.SchemaIngest, p, f.Data)) > 0 {
			s.opts.Logf("records: the ingest state %s is not valid and counts as no date", p)
			return check.IngestState{}, nil
		}
		st, _ := check.ParseIngest(f.Data)
		return st, nil
	}
	return check.IngestState{}, nil
}

func ingestStateOf(st check.IngestState) *ingestv1.IngestState {
	out := &ingestv1.IngestState{SessionId: st.SessionID, Source: st.Source}
	if !st.Until.IsZero() {
		out.IngestedUntil = timestamppb.New(st.Until)
	}
	return out
}

func targetName(st check.IngestState) string {
	if st.SessionID != "" {
		return "session " + st.SessionID
	}
	return st.Source
}
