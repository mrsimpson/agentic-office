package stage

import (
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	_ "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
)

// TypedRemark builds the session command for a remark that a participant types in the message box of
// the stage (dec-stage-input). It is a text utterance like any other typed remark. The command ID
// comes from the page, so a repeated send has no extra effect (dec-idempotent-commands).
//
// A guest types through the guest commands instead (dec-guest-access); the blank import of that
// interface is a stub too.
//
// This is a stub. The page has no message box yet, and nothing calls it: it only lets the model say
// that the stage requires if-session-commands. The work is tracked with dec-stage-input.
func TypedRemark(sessionID, commandID, participantID, text string) *sessioncommandsv1.SubmitUtteranceRequest {
	return &sessioncommandsv1.SubmitUtteranceRequest{
		SessionId:     sessionID,
		CommandId:     commandID,
		ParticipantId: participantID,
		Text:          text,
		Modality:      sessionstreamv1.Modality_MODALITY_TEXT,
	}
}
