package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	"github.com/mrsimpson/agentic-office/hub/identity/api/identityv1connect"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	guestcommandsv1 "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	"github.com/mrsimpson/agentic-office/hub/session/guestapi/guestcommandsv1connect"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
)

// guestClient is a guest of one session (dec-guest-access). It implements coreapi.Guest with the
// guest commands (if-guest-commands). The guest token is kept in memory only.
type guestClient struct {
	sid, pid, name string
	commands       guestcommandsv1connect.GuestCommandsServiceClient

	mu     sync.Mutex
	events chan *sessionstreamv1.Event
}

var _ coreapi.DialGuest = DialGuest

// DialGuest swaps the code of the invitation for a guest token (coreapi.DialGuest).
func DialGuest(ctx context.Context, cfg coreapi.GuestConfig) (coreapi.Guest, error) {
	hc, err := auth.HTTPClient(cfg.CACert)
	if err != nil {
		return nil, err
	}
	inv := cfg.Invitation
	identity := identityv1connect.NewIdentityServiceClient(newConnect(hc, inv.Hub))
	// Both answers have the same fields: the guest, the session and the token.
	var res interface {
		GetAccessToken() string
		GetParticipantId() string
		GetDisplayName() string
		GetSessionId() string
	}
	if inv.Admitted() {
		// The command of the page of the meeting: the same guest, admitted already.
		if res, err = identity.ExchangeClientCode(ctx, &identityv1.ExchangeClientCodeRequest{Code: inv.ClientCode}); err != nil {
			return nil, fmt.Errorf("open the command of the meeting page: %w", err)
		}
	} else if res, err = identity.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: inv.Code, DisplayName: cfg.DisplayName}); err != nil {
		return nil, fmt.Errorf("open the invitation: %w", err)
	}
	if res.GetSessionId() != inv.SessionID {
		return nil, fmt.Errorf("the link is for the session %q, not for %q", res.GetSessionId(), inv.SessionID)
	}
	cc := newConnect(hc, inv.Hub, auth.StaticToken(res.GetAccessToken()))
	return &guestClient{sid: res.GetSessionId(), pid: res.GetParticipantId(), name: res.GetDisplayName(),
		commands: guestcommandsv1connect.NewGuestCommandsServiceClient(cc), events: make(chan *sessionstreamv1.Event, 256)}, nil
}

func (g *guestClient) SessionID() string     { return g.sid }
func (g *guestClient) ParticipantID() string { return g.pid }
func (g *guestClient) DisplayName() string   { return g.name }

func (g *guestClient) Events() <-chan *sessionstreamv1.Event { return g.events }

// emit hands an event of an own command to the gateway view. A view that does not read loses
// events rather than blocking a command.
func (g *guestClient) emit(ev *sessionstreamv1.Event) {
	g.mu.Lock()
	defer g.mu.Unlock()
	select {
	case g.events <- ev:
	default:
	}
}

// result turns the result of a guest command into the result of a session command: the event as
// the guest knows it, with its ID, and without what only the log holds (the time of the hub).
func (g *guestClient) result(res *guestcommandsv1.Result, cmdID string, ev *sessionstreamv1.Event) *sessioncommandsv1.CommandResult {
	ev.Id, ev.SessionId, ev.CommandId, ev.ActorParticipantId = res.GetEventId(), g.sid, cmdID, g.pid
	ev.Type = events.TypeOf(ev)
	if !res.GetDuplicate() {
		g.emit(ev)
	}
	return &sessioncommandsv1.CommandResult{Event: ev, Duplicate: res.GetDuplicate()}
}

func admissionOf(s guestcommandsv1.AdmissionState) coreapi.Admission {
	switch s {
	case guestcommandsv1.AdmissionState_ADMISSION_STATE_ADMITTED:
		return coreapi.AdmissionAdmitted
	case guestcommandsv1.AdmissionState_ADMISSION_STATE_SENT_AWAY:
		return coreapi.AdmissionSentAway
	case guestcommandsv1.AdmissionState_ADMISSION_STATE_REMOVED:
		return coreapi.AdmissionRemoved
	case guestcommandsv1.AdmissionState_ADMISSION_STATE_SESSION_ENDED:
		return coreapi.AdmissionEnded
	}
	return coreapi.AdmissionWaiting
}

// Admission follows the admission of the guest. If the connection drops, it waits again: the
// guest keeps the place that a member gave them.
func (g *guestClient) Admission(ctx context.Context, report func(coreapi.Admission)) (coreapi.Admission, error) {
	last := coreapi.Admission("")
	backoff := 200 * time.Millisecond
	for {
		st, err := g.commands.WaitForAdmission(ctx, &guestcommandsv1.WaitForAdmissionRequest{SessionId: g.sid})
		if err == nil {
			for {
				var res *guestcommandsv1.WaitForAdmissionResponse
				if res, err = st.Receive(); err != nil {
					break
				}
				backoff = 200 * time.Millisecond
				if a := admissionOf(res.GetState()); a != last {
					last = a
					switch a {
					case coreapi.AdmissionEnded:
						g.emit(&sessionstreamv1.Event{Type: events.SessionEnded, SessionId: g.sid,
							Payload: &sessionstreamv1.Event_SessionEnded{SessionEnded: &sessionstreamv1.SessionEnded{}}})
					case coreapi.AdmissionRemoved:
						g.emit(&sessionstreamv1.Event{Type: events.ParticipantLeft, SessionId: g.sid,
							Payload: &sessionstreamv1.Event_ParticipantLeft{ParticipantLeft: &sessionstreamv1.ParticipantLeft{ParticipantId: g.pid}}})
					}
					if report != nil {
						report(a)
					}
				}
			}
			st.Close()
		}
		switch {
		case last.Final():
			return last, nil
		case ctx.Err() != nil:
			return last, ctx.Err()
		case connect.CodeOf(err) == connect.CodeFailedPrecondition:
			// The session has ended.
			if report != nil && last != coreapi.AdmissionEnded {
				report(coreapi.AdmissionEnded)
			}
			return coreapi.AdmissionEnded, nil
		case connect.CodeOf(err) == connect.CodePermissionDenied, connect.CodeOf(err) == connect.CodeUnauthenticated,
			connect.CodeOf(err) == connect.CodeInvalidArgument:
			return last, err
		case err != nil && !errors.Is(err, io.EOF) && connect.CodeOf(err) != connect.CodeUnavailable &&
			connect.CodeOf(err) != connect.CodeUnknown && connect.CodeOf(err) != connect.CodeDeadlineExceeded:
			return last, err
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 5*time.Second)
	}
}

// Join adds the admitted guest to the session. A guest who is in the session already, for example
// because they typed in the browser first, gets that join back; a participant joins once. If the
// client asks for the capture and that first join has none, the guest leaves and joins again with
// the capture, so that the log and the stage show the guest as captured. The admission holds
// across the leave. Only a guest does this: the leave of a member can end the session
// (dec-end-with-last-member).
func (g *guestClient) Join(ctx context.Context, captured bool) (*sessioncommandsv1.CommandResult, error) {
	cmdID := coreapi.NewCommandID()
	res, err := g.commands.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: g.sid, CommandId: cmdID, Captured: captured})
	if err != nil {
		return nil, err
	}
	if captured && res.GetResult().GetDuplicate() && !res.GetCaptured() {
		// This leave is a step of the join, not the end of the guest: it does not go to Events,
		// where the view of the guest would take it for "you left" and stop.
		if _, err := g.commands.Leave(ctx, &guestcommandsv1.LeaveRequest{SessionId: g.sid, CommandId: coreapi.NewCommandID()}); err != nil {
			return nil, fmt.Errorf("leave to join again with the microphone: %w", err)
		}
		cmdID = coreapi.NewCommandID()
		if res, err = g.commands.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: g.sid, CommandId: cmdID, Captured: true}); err != nil {
			return nil, fmt.Errorf("join again with the microphone: %w", err)
		}
	}
	return g.result(res.GetResult(), cmdID, &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_ParticipantJoined{
		ParticipantJoined: &sessionstreamv1.ParticipantJoined{ParticipantId: g.pid, DisplayName: g.name,
			Kind: sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN, Captured: captured, Guest: true}}}), nil
}

func (g *guestClient) Leave(ctx context.Context) (*sessioncommandsv1.CommandResult, error) {
	cmdID := coreapi.NewCommandID()
	res, err := g.commands.Leave(ctx, &guestcommandsv1.LeaveRequest{SessionId: g.sid, CommandId: cmdID})
	if err != nil {
		return nil, err
	}
	return g.result(res.GetResult(), cmdID, &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_ParticipantLeft{
		ParticipantLeft: &sessionstreamv1.ParticipantLeft{ParticipantId: g.pid}}}), nil
}

func (g *guestClient) Say(ctx context.Context, text string) (*sessioncommandsv1.CommandResult, error) {
	return g.SubmitUtterance(ctx, g.sid, coreapi.NewCommandID(), text, sessionstreamv1.Modality_MODALITY_TEXT, time.Time{}, false)
}

// SubmitUtterance implements coreapi.Speaker. sessionID must be the session of the guest.
func (g *guestClient) SubmitUtterance(ctx context.Context, sessionID, cmdID, text string, modality sessionstreamv1.Modality,
	transcribedAt time.Time, overlap bool) (*sessioncommandsv1.CommandResult, error) {
	req := &guestcommandsv1.SubmitUtteranceRequest{SessionId: sessionID, CommandId: cmdID, Text: text, Modality: modality, Overlap: overlap}
	if !transcribedAt.IsZero() {
		req.TranscribedAt = timestamppb.New(transcribedAt)
	}
	res, err := g.commands.SubmitUtterance(ctx, req)
	if err != nil {
		return nil, err
	}
	return g.result(res.GetResult(), cmdID, &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_UtteranceFinal{
		UtteranceFinal: &sessionstreamv1.UtteranceFinal{ParticipantId: g.pid, Text: text, Modality: modality,
			TranscribedAt: req.GetTranscribedAt(), Overlap: overlap}}}), nil
}

// SubmitTurnEnd implements coreapi.Speaker. A guest ends only the own turn.
func (g *guestClient) SubmitTurnEnd(ctx context.Context, sessionID, cmdID, participantID string) (*sessioncommandsv1.CommandResult, error) {
	if participantID != "" && participantID != g.pid {
		return nil, errors.New("a guest ends only the own turn")
	}
	res, err := g.commands.SubmitTurnEnd(ctx, &guestcommandsv1.SubmitTurnEndRequest{SessionId: sessionID, CommandId: cmdID})
	if err != nil {
		return nil, err
	}
	return g.result(res.GetResult(), cmdID, &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_TurnEnd{
		TurnEnd: &sessionstreamv1.TurnEnd{ParticipantId: g.pid}}}), nil
}

func (g *guestClient) Pause(ctx context.Context) (*sessioncommandsv1.CommandResult, error) {
	cmdID := coreapi.NewCommandID()
	res, err := g.commands.Pause(ctx, &guestcommandsv1.PauseRequest{SessionId: g.sid, CommandId: cmdID})
	if err != nil {
		return nil, err
	}
	return g.result(res.GetResult(), cmdID, &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_ParticipantPaused{
		ParticipantPaused: &sessionstreamv1.ParticipantPaused{ParticipantId: g.pid}}}), nil
}

func (g *guestClient) Resume(ctx context.Context) (*sessioncommandsv1.CommandResult, error) {
	cmdID := coreapi.NewCommandID()
	res, err := g.commands.Resume(ctx, &guestcommandsv1.ResumeRequest{SessionId: g.sid, CommandId: cmdID})
	if err != nil {
		return nil, err
	}
	return g.result(res.GetResult(), cmdID, &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_ParticipantResumed{
		ParticipantResumed: &sessionstreamv1.ParticipantResumed{ParticipantId: g.pid}}}), nil
}

func (g *guestClient) RaiseHand(ctx context.Context, topic string) (*sessioncommandsv1.CommandResult, error) {
	cmdID := coreapi.NewCommandID()
	res, err := g.commands.RaiseHand(ctx, &guestcommandsv1.RaiseHandRequest{SessionId: g.sid, CommandId: cmdID, Topic: topic})
	if err != nil {
		return nil, err
	}
	return g.result(res.GetResult(), cmdID, &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_HandRaised{
		HandRaised: &sessionstreamv1.HandRaised{ParticipantId: g.pid, Topic: topic}}}), nil
}

func (g *guestClient) MarkOffTheRecord(ctx context.Context, utteranceEventID uint32) (*sessioncommandsv1.CommandResult, error) {
	cmdID := coreapi.NewCommandID()
	res, err := g.commands.MarkOffTheRecord(ctx, &guestcommandsv1.MarkOffTheRecordRequest{SessionId: g.sid, CommandId: cmdID,
		UtteranceEventId: utteranceEventID})
	if err != nil {
		return nil, err
	}
	return g.result(res.GetResult(), cmdID, &sessionstreamv1.Event{Payload: &sessionstreamv1.Event_UtteranceOffTheRecord{
		UtteranceOffTheRecord: &sessionstreamv1.UtteranceOffTheRecord{UtteranceEventId: utteranceEventID}}}), nil
}

func (g *guestClient) StageLink(ctx context.Context) (string, error) {
	res, err := g.commands.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: g.sid})
	if err != nil {
		return "", err
	}
	return res.GetUrl(), nil
}
