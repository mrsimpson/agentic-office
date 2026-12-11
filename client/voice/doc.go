// Package voice is the speech output of the participant client (bb-voice): it speaks the text of
// agent utterances aloud on the device of the participant.
//
// The voice follows the local session log (if-local-log). It speaks the final text of an utterance
// of a participant of kind agent, in the order of the log, one at a time, through a speech program
// of the device (if-audio-out). Text only is read; no audio crosses the network, and the hub knows
// nothing of the voice.
//
// Rules:
//
//   - History is not spoken: only utterances after the join event of this participant.
//   - Never spoken: the own utterances, utterances of humans, placeholders of sentences off the
//     record. A sentence that goes off the record while it waits or is spoken is dropped, and the
//     speech is cut. A correction replaces the text of a sentence that waits.
//   - A human who speaks cuts the speech and empties the queue, because people get the floor.
//     So does the own pause, the end of the session and the own leave. While the speech runs,
//     the own ears are muted, so the own voice cannot cut it: the owner types or pauses.
//   - The queue holds at most QueueLimit utterances; the oldest are dropped first.
//   - While the speech program runs, Speaking is true. The participant client mutes the ears for
//     that time: the microphone does not hear the loudspeaker. This is a local signal, not a pause
//     event, so the stage shows nothing.
package voice
