package session

import (
	"context"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/mrsimpson/agentic-office/hub/identity/invitation"
	sessionactivityv1 "github.com/mrsimpson/agentic-office/hub/session/activityapi"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	guestcommandsv1 "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	"github.com/mrsimpson/agentic-office/hub/session/guestapi/guestcommandsv1connect"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
)

// Guests of a session (dec-guest-access). A guest is a human who takes part in one session and is
// no member of the tenant. This file holds the waiting room, the session commands with which a
// human member invites, admits and removes a guest, and the guest commands (if-guest-commands).
//
// The waiting room is kept next to the activities (activities, activity.go): in memory only, never
// in the log, the archive or a copy of a peer. It holds every guest who asked to be admitted, with
// where they stand. The meeting session checks it in every call of a guest.

// guestStanding is where a guest stands in the waiting room.
type guestStanding int

const (
	guestWaiting guestStanding = iota + 1
	guestAdmitted
	guestSentAway
	guestRemoved
)

// guestEntry is one guest in the waiting room of a session.
type guestEntry struct {
	id, name   string
	standing   guestStanding
	admittedBy string // the human member who admitted the guest
	since      time.Time
	streams    int // open WaitForAdmission streams of the guest
}

// UseGuests lets the service invite guests: it asks issuer for the links (if-guest-invitation).
// Call it before the service takes commands. Without it, an invitation fails.
func (s *Service) UseGuests(issuer invitation.Issuer) { s.inviter = issuer }

// guestEnter puts a guest into the waiting room, or finds them there, and counts one more open
// stream of the guest. It returns the entry as it is now.
func (as *activities) guestEnter(sid, id, name string, now time.Time) guestEntry {
	as.mu.Lock()
	defer as.mu.Unlock()
	sa := as.session(sid)
	e := sa.guests[id]
	if e == nil {
		e = &guestEntry{id: id, name: name, standing: guestWaiting, since: now}
		if sa.guests == nil {
			sa.guests = map[string]*guestEntry{}
		}
		sa.guests[id] = e
		sa.notify()
	}
	e.streams++
	return *e
}

// guestGone counts one open stream of a guest less. A guest who still waits and has no stream
// left leaves the waiting room.
func (as *activities) guestGone(sid, id string) {
	as.mu.Lock()
	defer as.mu.Unlock()
	sa := as.m[sid]
	if sa == nil {
		return
	}
	e := sa.guests[id]
	if e == nil {
		return
	}
	e.streams--
	if e.streams <= 0 && e.standing == guestWaiting {
		delete(sa.guests, id)
		sa.notify()
	}
}

// guest returns the entry of a guest and the channel that is closed at the next change of the
// waiting room or of the activities.
func (as *activities) guest(sid, id string) (guestEntry, bool, <-chan struct{}) {
	as.mu.Lock()
	defer as.mu.Unlock()
	sa := as.session(sid)
	if e := sa.guests[id]; e != nil {
		return *e, true, sa.changed
	}
	return guestEntry{}, false, sa.changed
}

// admit admits a waiting guest. Admitting an admitted guest again changes nothing.
func (as *activities) admit(sid, id, by string) error {
	as.mu.Lock()
	defer as.mu.Unlock()
	sa := as.session(sid)
	e := sa.guests[id]
	switch {
	case e == nil:
		return notFound("no such guest in the waiting room: the guest must wait for the admission first")
	case e.standing == guestAdmitted:
		return nil
	case e.standing != guestWaiting:
		return precondition("the guest was sent away or removed; invite them again")
	}
	e.standing, e.admittedBy = guestAdmitted, by
	sa.notify()
	return nil
}

// remove sends a waiting guest away or removes an admitted one. It reports whether the waiting
// room knows the guest.
func (as *activities) remove(sid, id string) bool {
	as.mu.Lock()
	defer as.mu.Unlock()
	sa := as.session(sid)
	e := sa.guests[id]
	if e == nil {
		return false
	}
	switch e.standing {
	case guestWaiting:
		e.standing = guestSentAway
	case guestAdmitted:
		e.standing = guestRemoved
	default:
		return true
	}
	sa.notify()
	return true
}

// waiting returns the guests who wait for the admission, in the order they came. The caller holds
// as.mu.
func (sa *sessionActivities) waiting() []*sessionactivityv1.WaitingGuest {
	var out []*sessionactivityv1.WaitingGuest
	for _, e := range sa.guests {
		if e.standing == guestWaiting {
			out = append(out, &sessionactivityv1.WaitingGuest{GuestId: e.id, DisplayName: e.name, Since: timestamppb.New(e.since)})
		}
	}
	slices.SortFunc(out, func(a, b *sessionactivityv1.WaitingGuest) int {
		if c := a.GetSince().AsTime().Compare(b.GetSince().AsTime()); c != 0 {
			return c
		}
		return strings.Compare(a.GetGuestId(), b.GetGuestId())
	})
	return out
}

// inSession returns the participant with this ID if it is in the session now, else nil. The
// caller holds st.mu.
func (st *state) inSession(pid string) *participant {
	if pt := st.participants[pid]; pt != nil && !pt.left {
		return pt
	}
	return nil
}

// guestReads checks a guest who reads the session through the stage, and returns the channel that
// is closed at the next change of the waiting room.
func (s *Service) guestReads(sid string, c Caller) (<-chan struct{}, error) {
	_, _, changed := s.activity.guest(sid, c.ParticipantID)
	st, err := s.lock(sid)
	if err != nil {
		return nil, err
	}
	defer st.mu.Unlock()
	if st.ended {
		// The stream ends with session.ended by itself.
		return changed, nil
	}
	return changed, s.checkGuest(sid, c, st)
}

// isGuest reports whether a participant of the session joined as a guest.
func (p *participant) isGuest() bool {
	return p != nil && p.joined.GetParticipantJoined().GetGuest()
}

// humanMember reports whether a participant is a human member of the tenant: a registered human,
// no guest and no imported speaker.
func (p *participant) humanMember() bool {
	if p == nil {
		return false
	}
	j := p.joined.GetParticipantJoined()
	return j.GetKind() == sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN && !j.GetGuest() && !j.GetImported()
}

// lastHumanMember reports whether the participant is a human member who is in the session, and no
// other human member is in it. Guests, agents and imported speakers do not count
// (dec-end-with-last-member). The caller holds st.mu.
func (st *state) lastHumanMember(pid string) bool {
	if !st.inSession(pid).humanMember() {
		return false
	}
	for id, pt := range st.participants {
		if id != pid && !pt.left && pt.humanMember() {
			return false
		}
	}
	return true
}

// checkGuest is the check of every call of a guest (dec-guest-access): the session of the token,
// the end of the session, the admission and the removal. The caller holds st.mu.
func (s *Service) checkGuest(sid string, c Caller, st *state) error {
	if c.GuestSessionID != sid {
		return connect.NewError(connect.CodePermissionDenied, "the guest token is for another session")
	}
	if st.ended {
		return precondition("the session has ended")
	}
	e, ok, _ := s.activity.guest(sid, c.ParticipantID)
	switch {
	case !ok || e.standing == guestWaiting:
		return connect.NewError(connect.CodePermissionDenied, "a human member of the session has not admitted you yet: wait for the admission")
	case e.standing == guestSentAway:
		return connect.NewError(connect.CodePermissionDenied, "a human member of the session sent you away")
	case e.standing == guestRemoved:
		return connect.NewError(connect.CodePermissionDenied, "a human member of the session removed you")
	}
	return nil
}

// lockMember returns the locked state of a running session for a session command of a human
// member who is in the session: only such a member invites, admits and removes guests. The caller
// must unlock st.mu.
func (s *Service) lockMember(ctx context.Context, sid, pid string) (*state, error) {
	switch {
	case sid == "":
		return nil, invalid("session_id is required")
	case pid == "":
		return nil, invalid("participant_id is required")
	}
	caller, err := s.auth.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if caller.ParticipantID == "" || caller.StageSessionID != "" || caller.GuestSessionID != "" {
		return nil, connect.NewError(connect.CodePermissionDenied, "a stage link or a guest cannot send this command")
	}
	if pid != caller.ParticipantID {
		return nil, connect.NewError(connect.CodePermissionDenied, "participant_id must be the participant of the access token")
	}
	if caller.Kind != sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN {
		return nil, connect.NewError(connect.CodePermissionDenied, "only a human member who is in the session invites, admits and removes guests")
	}
	st, err := s.lock(sid)
	if err != nil {
		return nil, err
	}
	err = func() error {
		// The waiting room belongs to a running session of the schema of this hub: a session of an
		// older schema is ended by its first write (dec-session-schema).
		if st.schema != sessionstreamv1.Schema {
			return precondition("the session has the older schema \"" + st.schema + "\" and takes no guests; start a new session")
		}
		if err := st.checkRestored(); err != nil {
			return err
		}
		if st.importing || st.importer != "" {
			return precondition("an imported session takes no guests")
		}
		if st.ended {
			return precondition("the session has ended")
		}
		pt := st.participants[pid]
		switch {
		case pt == nil:
			return notFound("participant_id is not a participant of this session")
		case pt.left:
			return precondition("the participant has left the session")
		case !pt.humanMember():
			return connect.NewError(connect.CodePermissionDenied, "only a human member who is in the session invites, admits and removes guests")
		}
		return nil
	}()
	if err != nil {
		st.mu.Unlock()
		return nil, err
	}
	return st, nil
}

// InviteGuest returns an invitation link for one guest (dec-guest-access). The waiting room is
// not part of the log, so the command creates no event.
func (s *Service) InviteGuest(ctx context.Context, req *sessioncommandsv1.InviteGuestRequest) (*sessioncommandsv1.InviteGuestResponse, error) {
	if req.GetCommandId() == "" {
		return nil, invalid("command_id is required")
	}
	st, err := s.lockMember(ctx, req.GetSessionId(), req.GetParticipantId())
	if err != nil {
		return nil, err
	}
	defer st.mu.Unlock()
	if s.inviter == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, "this hub invites no guests")
	}
	if prev := s.activity.invited(req.GetSessionId(), req.GetCommandId()); prev != nil {
		if prev.by != req.GetParticipantId() {
			return nil, connect.NewError(connect.CodeAlreadyExists, "command_id was already used for another command")
		}
		return prev.res, nil
	}
	l, err := s.inviter.Invite(req.GetSessionId())
	if err != nil {
		return nil, err
	}
	res := &sessioncommandsv1.InviteGuestResponse{Url: l.URL, ExpiresAt: timestamppb.New(l.ExpiresAt)}
	s.activity.keepInvite(req.GetSessionId(), req.GetCommandId(), &invite{by: req.GetParticipantId(), res: res})
	return res, nil
}

// invite is the answer to an InviteGuest command, kept for its repetition.
type invite struct {
	by  string
	res *sessioncommandsv1.InviteGuestResponse
}

func (as *activities) invited(sid, commandID string) *invite {
	as.mu.Lock()
	defer as.mu.Unlock()
	return as.session(sid).invites[commandID]
}

func (as *activities) keepInvite(sid, commandID string, i *invite) {
	as.mu.Lock()
	defer as.mu.Unlock()
	sa := as.session(sid)
	if sa.invites == nil {
		sa.invites = map[string]*invite{}
	}
	sa.invites[commandID] = i
}

// AdmitGuest admits a guest who waits (dec-guest-access). It creates no event: the join of the
// guest names the member who admitted them.
func (s *Service) AdmitGuest(ctx context.Context, req *sessioncommandsv1.AdmitGuestRequest) (*sessioncommandsv1.AdmitGuestResponse, error) {
	if req.GetGuestId() == "" {
		return nil, invalid("guest_id is required")
	}
	st, err := s.lockMember(ctx, req.GetSessionId(), req.GetParticipantId())
	if err != nil {
		return nil, err
	}
	defer st.mu.Unlock()
	if err := s.activity.admit(req.GetSessionId(), req.GetGuestId(), req.GetParticipantId()); err != nil {
		return nil, err
	}
	return &sessioncommandsv1.AdmitGuestResponse{}, nil
}

// RemoveGuest sends a waiting guest away or removes an admitted one (dec-guest-access). It works
// at once: the meeting session refuses every later call of the guest. For a guest who is in the
// session, it appends participant.left with the member as the actor; else it creates no event.
func (s *Service) RemoveGuest(ctx context.Context, req *sessioncommandsv1.RemoveGuestRequest) (*sessioncommandsv1.RemoveGuestResponse, error) {
	sid, gid := req.GetSessionId(), req.GetGuestId()
	switch {
	case req.GetCommandId() == "":
		return nil, invalid("command_id is required")
	case gid == "":
		return nil, invalid("guest_id is required")
	}
	st, err := s.lockMember(ctx, sid, req.GetParticipantId())
	if err != nil {
		return nil, err
	}
	defer st.mu.Unlock()
	prev, err := s.store.ByCommand(sid, req.GetCommandId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "read session log: "+err.Error())
	}
	if prev != nil {
		if prev.GetType() != events.ParticipantLeft || prev.GetActorParticipantId() != req.GetParticipantId() ||
			prev.GetParticipantLeft().GetParticipantId() != gid {
			return nil, connect.NewError(connect.CodeAlreadyExists, "command_id was already used for another command")
		}
		return &sessioncommandsv1.RemoveGuestResponse{Result: &sessioncommandsv1.CommandResult{Event: prev, Duplicate: true}}, nil
	}
	pt := st.participants[gid]
	known := s.activity.remove(sid, gid)
	if !known && !pt.isGuest() {
		return nil, notFound("guest_id is no guest of this session")
	}
	res := &sessioncommandsv1.RemoveGuestResponse{}
	if pt.isGuest() && !pt.left {
		ev := &sessionstreamv1.Event{SessionId: sid, CommandId: req.GetCommandId(), ActorParticipantId: req.GetParticipantId(),
			Payload: &sessionstreamv1.Event_ParticipantLeft{ParticipantLeft: &sessionstreamv1.ParticipantLeft{ParticipantId: gid}}}
		if err := s.appendEvent(sid, st, ev); err != nil {
			return nil, err
		}
		res.Result = &sessioncommandsv1.CommandResult{Event: ev}
	}
	return res, nil
}

// Guests returns the guest commands of the service (if-guest-commands).
func (s *Service) Guests() *Guests { return &Guests{s: s} }

// Guests implements the guest commands (if-guest-commands): the only interface that a guest token
// opens. Every command runs as the guest of the token, in the session of the token.
type Guests struct{ s *Service }

var _ guestcommandsv1connect.GuestCommandsServiceHandler = (*Guests)(nil)

// caller returns the guest who makes a call for a session.
func (g *Guests) caller(ctx context.Context, sid string) (Caller, error) {
	if sid == "" {
		return Caller{}, invalid("session_id is required")
	}
	c, err := g.s.auth.Caller(ctx)
	if err != nil {
		return Caller{}, err
	}
	if c.GuestSessionID == "" {
		return Caller{}, connect.NewError(connect.CodePermissionDenied, "only a guest uses the guest commands")
	}
	if c.GuestSessionID != sid {
		return Caller{}, connect.NewError(connect.CodePermissionDenied, "the guest token is for another session")
	}
	return c, nil
}

// WaitForAdmission implements the RPC: the guest is in the waiting room while the stream is open,
// and learns every change of the admission.
func (g *Guests) WaitForAdmission(ctx context.Context, req *guestcommandsv1.WaitForAdmissionRequest, stream guestcommandsv1connect.GuestCommandsServiceWaitForAdmissionServerStream) error {
	s, sid := g.s, req.GetSessionId()
	c, err := g.caller(ctx, sid)
	if err != nil {
		return err
	}
	if c.StageSessionID != "" {
		return connect.NewError(connect.CodePermissionDenied, "a stage link cannot wait for the admission")
	}
	st, err := s.lock(sid)
	if err != nil {
		return err
	}
	err = func() error {
		defer st.mu.Unlock()
		// The waiting room belongs to a running session of the schema of this hub: a session of an
		// older schema is ended by its first write (dec-session-schema).
		if st.schema != sessionstreamv1.Schema {
			return precondition("the session has the older schema \"" + st.schema + "\" and takes no guests; start a new session")
		}
		if st.ended {
			return precondition("the session has ended")
		}
		if st.importing || st.importer != "" {
			return precondition("an imported session takes no guests")
		}
		// Under the lock of the session, so the end cannot come between the check and the entry.
		s.activity.guestEnter(sid, c.ParticipantID, c.DisplayName, time.Now())
		return nil
	}()
	if err != nil {
		return err
	}
	defer s.activity.guestGone(sid, c.ParticipantID)
	if err := stream.SendHeaders(); err != nil {
		return err
	}
	var sent guestcommandsv1.AdmissionState
	for {
		e, ok, changed := s.activity.guest(sid, c.ParticipantID)
		st, err := s.lock(sid)
		if err != nil {
			return err
		}
		ended := st.ended
		st.mu.Unlock()
		state, final := guestcommandsv1.AdmissionState_ADMISSION_STATE_WAITING, false
		switch {
		case ended:
			state, final = guestcommandsv1.AdmissionState_ADMISSION_STATE_SESSION_ENDED, true
		case !ok:
			// The waiting room forgot the guest: it only does so at the end of the session.
			state, final = guestcommandsv1.AdmissionState_ADMISSION_STATE_SESSION_ENDED, true
		case e.standing == guestAdmitted:
			state = guestcommandsv1.AdmissionState_ADMISSION_STATE_ADMITTED
		case e.standing == guestSentAway:
			state, final = guestcommandsv1.AdmissionState_ADMISSION_STATE_SENT_AWAY, true
		case e.standing == guestRemoved:
			state, final = guestcommandsv1.AdmissionState_ADMISSION_STATE_REMOVED, true
		}
		if state != sent {
			if err := stream.Send(&guestcommandsv1.WaitForAdmissionResponse{State: state}); err != nil {
				return err
			}
			sent = state
		}
		if final {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-c.Done:
			return connect.NewError(connect.CodeUnauthenticated, "guest token expired")
		case <-changed:
		}
	}
}

// run carries out a command of the guest of the token.
func (g *Guests) run(ctx context.Context, sid string, c command, isJoin bool) (*guestcommandsv1.Result, error) {
	caller, err := g.caller(ctx, sid)
	if err != nil {
		return nil, err
	}
	c.sessionID, c.guest = sid, true
	if !isJoin {
		c.participantID = caller.ParticipantID
	}
	res, err := g.s.run(ctx, c, isJoin)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.Result{EventId: res.GetEvent().GetId(), Duplicate: res.GetDuplicate()}, nil
}

// Join adds the admitted guest to the session. The join event marks the participant as a guest
// and names the member who admitted them.
func (g *Guests) Join(ctx context.Context, req *guestcommandsv1.JoinRequest) (*guestcommandsv1.JoinResponse, error) {
	sid := req.GetSessionId()
	var pid string
	// A guest who types in the browser joins there: the token of the stage link may join.
	res, err := g.run(ctx, sid, command{commandID: req.GetCommandId(), types: []string{events.ParticipantJoined}, stageInput: true,
		build: func(_ *state, c Caller) (*sessionstreamv1.Event, error) {
			if c.StageSessionID != "" && req.GetCaptured() {
				return nil, connect.NewError(connect.CodePermissionDenied, "a page of the stage joins without a microphone")
			}
			e, _, _ := g.s.activity.guest(sid, c.ParticipantID)
			pid = c.ParticipantID
			return &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_ParticipantJoined{ParticipantJoined: &sessionstreamv1.ParticipantJoined{
				ParticipantId: c.ParticipantID, DisplayName: c.DisplayName, Kind: sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN,
				Captured: req.GetCaptured(), Guest: true, AdmittedBy: e.admittedBy,
			}}}, nil
		}}, true)
	if err != nil {
		return nil, err
	}
	if pid == "" {
		// A repeated join: the participant is the guest of the token.
		c, err := g.caller(ctx, sid)
		if err != nil {
			return nil, err
		}
		pid = c.ParticipantID
	}
	out := &guestcommandsv1.JoinResponse{ParticipantId: pid, Result: res, Captured: req.GetCaptured()}
	if res.GetDuplicate() {
		// The capture of the join that counts: the first one.
		if st, err := g.s.lock(sid); err == nil {
			if pt := st.participants[pid]; pt != nil {
				out.Captured = pt.joined.GetParticipantJoined().GetCaptured()
			}
			st.mu.Unlock()
		}
	}
	return out, nil
}

func (g *Guests) Leave(ctx context.Context, req *guestcommandsv1.LeaveRequest) (*guestcommandsv1.LeaveResponse, error) {
	res, err := g.run(ctx, req.GetSessionId(), command{commandID: req.GetCommandId(), types: []string{events.ParticipantLeft},
		build: func(_ *state, c Caller) (*sessionstreamv1.Event, error) {
			return &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_ParticipantLeft{
				ParticipantLeft: &sessionstreamv1.ParticipantLeft{ParticipantId: c.ParticipantID}}}, nil
		}}, false)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.LeaveResponse{Result: res}, nil
}

// SubmitUtterance appends an utterance of the guest. The token of the stage link of a guest sends
// typed text only (dec-stage-input).
func (g *Guests) SubmitUtterance(ctx context.Context, req *guestcommandsv1.SubmitUtteranceRequest) (*guestcommandsv1.SubmitUtteranceResponse, error) {
	if err := checkUtterance(req.GetText(), req.GetModality(), req.GetOverlap()); err != nil {
		return nil, err
	}
	res, err := g.run(ctx, req.GetSessionId(), command{commandID: req.GetCommandId(), types: []string{events.UtteranceFinal},
		stageInput: req.GetModality() == sessionstreamv1.Modality_MODALITY_TEXT,
		build: func(_ *state, c Caller) (*sessionstreamv1.Event, error) {
			return &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_UtteranceFinal{UtteranceFinal: &sessionstreamv1.UtteranceFinal{
				ParticipantId: c.ParticipantID, Text: req.GetText(), Modality: req.GetModality(),
				TranscribedAt: req.GetTranscribedAt(), Overlap: req.GetOverlap(),
			}}}, nil
		}}, false)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.SubmitUtteranceResponse{Result: res}, nil
}

// SubmitTurnEnd appends turn.end of the guest. The token of the stage link of a guest sends it after
// a typed remark (dec-stage-input).
func (g *Guests) SubmitTurnEnd(ctx context.Context, req *guestcommandsv1.SubmitTurnEndRequest) (*guestcommandsv1.SubmitTurnEndResponse, error) {
	res, err := g.run(ctx, req.GetSessionId(), command{commandID: req.GetCommandId(), types: []string{events.TurnEnd}, stageInput: true,
		build: func(_ *state, c Caller) (*sessionstreamv1.Event, error) {
			return &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_TurnEnd{TurnEnd: &sessionstreamv1.TurnEnd{ParticipantId: c.ParticipantID}}}, nil
		}}, false)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.SubmitTurnEndResponse{Result: res}, nil
}

func (g *Guests) Pause(ctx context.Context, req *guestcommandsv1.PauseRequest) (*guestcommandsv1.PauseResponse, error) {
	res, err := g.run(ctx, req.GetSessionId(), command{commandID: req.GetCommandId(), types: []string{events.ParticipantPaused},
		build: func(st *state, c Caller) (*sessionstreamv1.Event, error) { return pauseEvent(st, c.ParticipantID) }}, false)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.PauseResponse{Result: res}, nil
}

func (g *Guests) Resume(ctx context.Context, req *guestcommandsv1.ResumeRequest) (*guestcommandsv1.ResumeResponse, error) {
	res, err := g.run(ctx, req.GetSessionId(), command{commandID: req.GetCommandId(), types: []string{events.ParticipantResumed},
		build: func(st *state, c Caller) (*sessionstreamv1.Event, error) { return resumeEvent(st, c.ParticipantID) }}, false)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.ResumeResponse{Result: res}, nil
}

func (g *Guests) RaiseHand(ctx context.Context, req *guestcommandsv1.RaiseHandRequest) (*guestcommandsv1.RaiseHandResponse, error) {
	res, err := g.run(ctx, req.GetSessionId(), command{commandID: req.GetCommandId(), types: []string{events.HandRaised},
		build: func(_ *state, c Caller) (*sessionstreamv1.Event, error) {
			return &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_HandRaised{HandRaised: &sessionstreamv1.HandRaised{
				ParticipantId: c.ParticipantID, Topic: req.GetTopic()}}}, nil
		}}, false)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.RaiseHandResponse{Result: res}, nil
}

// MarkOffTheRecord marks an own utterance of the guest off the record, while the session runs.
func (g *Guests) MarkOffTheRecord(ctx context.Context, req *guestcommandsv1.MarkOffTheRecordRequest) (*guestcommandsv1.MarkOffTheRecordResponse, error) {
	res, err := g.run(ctx, req.GetSessionId(), command{commandID: req.GetCommandId(), types: []string{events.UtteranceOffTheRecord},
		build: func(st *state, c Caller) (*sessionstreamv1.Event, error) {
			return offTheRecordEvent(st, c.ParticipantID, req.GetUtteranceEventId())
		}}, false)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.MarkOffTheRecordResponse{Result: res}, nil
}

// admitted returns the admitted guest who makes a call with a guest token, for a link of the guest.
func (g *Guests) admitted(ctx context.Context, sid string) (Caller, error) {
	s := g.s
	c, err := g.caller(ctx, sid)
	if err != nil {
		return Caller{}, err
	}
	if c.StageSessionID != "" {
		return Caller{}, connect.NewError(connect.CodePermissionDenied, "a stage link cannot create a link")
	}
	st, err := s.lock(sid)
	if err != nil {
		return Caller{}, err
	}
	defer st.mu.Unlock()
	if err := s.checkGuest(sid, c, st); err != nil {
		return Caller{}, err
	}
	if s.inviter == nil {
		return Caller{}, connect.NewError(connect.CodeUnimplemented, "this hub invites no guests")
	}
	return c, nil
}

// CreateStageLink returns a stage link for the admitted guest.
func (g *Guests) CreateStageLink(ctx context.Context, req *guestcommandsv1.CreateStageLinkRequest) (*guestcommandsv1.CreateStageLinkResponse, error) {
	c, err := g.admitted(ctx, req.GetSessionId())
	if err != nil {
		return nil, err
	}
	l, err := g.s.inviter.GuestStageLink(req.GetSessionId(), c.ParticipantID, c.DisplayName)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.CreateStageLinkResponse{Url: l.URL, ExpiresAt: timestamppb.New(l.ExpiresAt)}, nil
}

// CreateClientCode returns a link with a client code for the admitted guest: the client of the
// guest swaps it for a token of the same guest (dec-guest-access).
func (g *Guests) CreateClientCode(ctx context.Context, req *guestcommandsv1.CreateClientCodeRequest) (*guestcommandsv1.CreateClientCodeResponse, error) {
	c, err := g.admitted(ctx, req.GetSessionId())
	if err != nil {
		return nil, err
	}
	l, err := g.s.inviter.ClientCode(req.GetSessionId(), c.ParticipantID, c.DisplayName)
	if err != nil {
		return nil, err
	}
	return &guestcommandsv1.CreateClientCodeResponse{Url: l.URL, ExpiresAt: timestamppb.New(l.ExpiresAt)}, nil
}
