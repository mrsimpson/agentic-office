package ears

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mrsimpson/agentic-office/client/ears/audio"
	"github.com/mrsimpson/agentic-office/client/ears/speaker"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
)

// RecordOptions say what a local recording listens to and how it names the speakers
// (dec-local-recording).
type RecordOptions struct {
	// Config is the audio source and the models, as for the ears. A voice print is required.
	Config
	// Owner is the display name of the owner of the device.
	Owner string
	// Source and Title go into the conversation.
	Source, Title string
	// Write receives the conversation after every utterance and at the end, so that a crash
	// loses at most the sentence that was being transcribed. It holds text only.
	Write func(*coreapi.Conversation) error
}

// Participant IDs of a recording: the owner, and "speaker-<n>" for the other voices.
const (
	recordOwnerID   = "owner"
	recordSpeakerID = "speaker-%d"
	recordSpeaker   = "Speaker %d"
)

// stretch is a part of a sentence of one voice: voice 0 is the owner, n > 0 the n-th other voice.
type stretch struct {
	samples []float32
	at      time.Time
	voice   int
}

// Record transcribes a conversation in the room on this device until ctx ends or the WAV file is
// over (dec-local-recording). The voice print tells the owner from the other voices, and the
// other voices are told apart from each other by their embeddings. Audio is held in memory for
// one sentence at a time and never written or sent; the result is a conversation in the import
// format. Sentences that were heard before ctx ended are still transcribed. Call Prepare first.
func Record(ctx context.Context, o RecordOptions, progress func(string)) (*coreapi.Conversation, error) {
	say := func(format string, a ...any) {
		if progress != nil {
			progress(fmt.Sprintf(format, a...))
		}
	}
	if o.printFile == "" {
		return nil, errors.New("a recording needs your voice print, so that it can tell you from the others: " +
			"run \"office voice enrol\" first")
	}
	p, err := speaker.LoadPrint(o.printFile)
	if err != nil {
		return nil, err
	}
	sm, err := speaker.Load(o.speakerFile)
	if err != nil {
		return nil, fmt.Errorf("load the speaker model %s: %w", o.speakerFile, err)
	}
	gate := speaker.NewGate(sm, p.Embedding)
	tr, err := newTranscriber(o.Model, o.Language, o.Threads)
	if err != nil {
		return nil, fmt.Errorf("load Whisper model %s: %w", o.Model, err)
	}
	defer tr.close()
	vad, err := newSilero(o.VADModel, 1)
	if err != nil {
		return nil, err
	}
	defer vad.close()
	seg := &segmenter{vad: vad, threshold: float32(o.VADThreshold), negThresh: float32(max(o.VADThreshold-0.15, 0.01)),
		endSilence: o.EndSilence, turnSilence: max(o.TurnSilence, o.EndSilence), minSpeech: 250 * time.Millisecond,
		maxSpeech: 25 * time.Second, preRoll: 300 * time.Millisecond}

	var src audio.Source
	name := ""
	if o.WAV != "" {
		src, name = &fastWAV{samples: o.samples}, o.WAV
	} else {
		src, name = &audio.MicSource{Recorder: *o.recorder}, o.recorder.Label
	}

	conv := &coreapi.Conversation{Source: o.Source, Title: o.Title}
	ids := map[int]string{}
	participant := func(voice int) string {
		if id, ok := ids[voice]; ok {
			return id
		}
		id, display := recordOwnerID, o.Owner
		if voice > 0 {
			id, display = fmt.Sprintf(recordSpeakerID, voice), fmt.Sprintf(recordSpeaker, voice)
		}
		ids[voice] = id
		conv.Participants = append(conv.Participants, coreapi.ConversationParticipant{ID: id, Name: display, Kind: "human"})
		return id
	}
	write := func() error {
		if o.Write == nil {
			return nil
		}
		return o.Write(conv)
	}

	// The source stops with ctx; transcription goes on until every sentence that was heard is done.
	frames := make(chan audio.Frame, 64)
	srcErr := make(chan error, 1)
	go func() {
		defer close(frames)
		srcErr <- src.Run(ctx, frames, func() bool { return false })
	}()
	segs := make(chan *segment, 256)
	done := make(chan error, 1)
	go func() {
		voices := &speaker.Voices{}
		prev := ""
		var werr error
		for s := range segs {
			if s.turnEnd {
				continue
			}
			v := gate.Judge(s.samples)
			var parts []stretch
			for _, r := range v.Runs {
				parts = append(parts, stretch{samples: s.samples[r.Start:r.End], at: offset(s.speechStart, r.Start)})
			}
			for _, x := range v.Others {
				voice, scores := voices.Assign(x.Embedding)
				if o.Debug {
					say("%s", voiceDebug(x.End-x.Start, voice, scores))
				}
				parts = append(parts, stretch{samples: s.samples[x.Start:x.End], at: offset(s.speechStart, x.Start), voice: voice})
			}
			sort.SliceStable(parts, func(i, j int) bool { return parts[i].at.Before(parts[j].at) })
			for _, x := range parts {
				tr.setPrompt(buildPrompt(o.terms, []string{o.Owner}, prev).text)
				text, err := tr.transcribe(x.samples)
				if err != nil {
					say("skipped a sentence: whisper: %v", err)
					continue
				}
				if text == "" {
					continue
				}
				prev = text
				conv.Utterances = append(conv.Utterances, coreapi.ConversationUtterance{Speaker: participant(x.voice), Text: text,
					Time: x.at.UTC().Format(time.RFC3339Nano), Modality: "voice"})
				who := o.Owner
				if x.voice > 0 {
					who = fmt.Sprintf(recordSpeaker, x.voice)
				}
				say("%s: %s", who, text)
				if err := write(); err != nil && werr == nil {
					werr = err
				}
			}
		}
		done <- werr
	}()

	say("recording from %s; you are %s, the other voices become Speaker 1, 2, ... Ctrl+C ends the recording", name, o.Owner)
	var last time.Time
	var vadErr error
	for f := range frames {
		last = f.At
		out, err := seg.push(f.Samples, f.At)
		if err != nil {
			vadErr = err
			break
		}
		for _, s := range out {
			segs <- s
		}
	}
	for range frames {
	}
	if s := seg.flush(last); s != nil && vadErr == nil {
		segs <- s
	}
	if ctx.Err() != nil {
		say("transcribing what was said before the end")
	}
	close(segs)
	werr := <-done
	if err := errors.Join(vadErr, <-srcErr, werr); err != nil {
		return conv, err
	}
	return conv, write()
}

// voiceDebug is the --debug line of a stretch of another voice: its length, its similarity to
// each voice heard before, and the speaker it went to. It holds no text and no audio.
func voiceDebug(samples, voice int, scores []float32) string {
	var w []string
	for i, s := range scores {
		w = append(w, fmt.Sprintf("Speaker %d %.2f", i+1, s))
	}
	known := "none heard before"
	if len(w) > 0 {
		known = strings.Join(w, ", ")
	}
	verdict := fmt.Sprintf("Speaker %d", voice)
	if voice > len(scores) {
		verdict = fmt.Sprintf("new voice, Speaker %d", voice)
	}
	return fmt.Sprintf("voices: %.1f s of another voice; similarity %s (same voice from %.2f): %s",
		float64(samples)/audio.SampleRate, known, speaker.SameVoice, verdict)
}

// offset is the time of the sample i of a sentence that started at start.
func offset(start time.Time, i int) time.Time {
	return start.Add(time.Duration(i) * time.Second / audio.SampleRate)
}
