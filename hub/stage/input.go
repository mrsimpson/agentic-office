package stage

import (
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
)

// TypedRemark builds the session command for a remark that a member types in the message box of
// the stage (dec-stage-input). It is a text utterance like any other typed remark. The command ID
// comes from the page, so a repeated send has no extra effect (dec-idempotent-commands).
//
// A guest types through the guest commands instead (dec-guest-access); see Handler.say.
func TypedRemark(sessionID, commandID, participantID, text string) *sessioncommandsv1.SubmitUtteranceRequest {
	return &sessioncommandsv1.SubmitUtteranceRequest{
		SessionId:     sessionID,
		CommandId:     commandID,
		ParticipantId: participantID,
		Text:          text,
		Modality:      sessionstreamv1.Modality_MODALITY_TEXT,
	}
}

// EndOfRemark builds the signal that ends the turn of a member after a typed remark. A typed
// remark is a finished turn, like a spoken one that the ears end. An agent that wakes at a change
// of speaker needs this signal (dec-stage-input). The command ID comes from the page, so a repeated
// send ends the turn once.
func EndOfRemark(sessionID, commandID, participantID string) *sessioncommandsv1.SubmitSignalRequest {
	return &sessioncommandsv1.SubmitSignalRequest{
		SessionId:     sessionID,
		CommandId:     commandID,
		ParticipantId: participantID,
		Signal: &sessioncommandsv1.SubmitSignalRequest_TurnEnd{
			TurnEnd: &sessionstreamv1.TurnEnd{ParticipantId: participantID}},
	}
}
