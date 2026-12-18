package ears

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mrsimpson/agentic-office/client/ears/audio"
	"github.com/mrsimpson/agentic-office/client/ears/speaker"
)

// DebugVoiceOptions say where the speech comes from and which voice print judges it.
type DebugVoiceOptions struct {
	// WAV is a recording to judge instead of the microphone.
	WAV string
	// VoicePrint is the voice print file. Empty means OFFICE_VOICE_PRINT, then DefaultVoicePrintFile.
	VoicePrint string
	// VADModel is the Silero VAD model (env OFFICE_VAD_MODEL), as for the ears.
	VADModel string
	// MicDevice is the input to record when WAV is empty (env OFFICE_MIC_DEVICE).
	MicDevice string
	// Seconds is how long the microphone listens. Zero means DefaultDebugSeconds.
	Seconds int
}

// DefaultDebugSeconds is how long "office voice debug" listens to the microphone.
const DefaultDebugSeconds = 30

// VoiceDebugSentence is what the ears would do with one sentence. It holds no text and no audio.
type VoiceDebugSentence struct {
	// AtMs is the start of the speech, counted from the start of the audio.
	AtMs int64 `json:"atMs"`
	// AudioMs is the length of the sentence as the ears cut it; SpeechMs is the part of it that the
	// VAD counted as speech.
	AudioMs  int64 `json:"audioMs"`
	SpeechMs int64 `json:"speechMs"`
	// Score is the best similarity of a window to the voice print.
	Score float64 `json:"score"`
	// Windows are the similarities that the decision rests on, with the middle of each window in
	// ms from the start of the sentence.
	Windows []GateWindow `json:"windows,omitempty"`
	// KeptMs are the stretches of the sentence that would go to Whisper.
	KeptMs [][2]int64 `json:"keptMs,omitempty"`
	// DroppedMs is the speech that the gate drops as another voice.
	DroppedMs int64 `json:"droppedMs"`
	// Overlap is true when the sentence would carry the overlap hint.
	Overlap bool `json:"overlap,omitempty"`
	// Outcome is "transcribed", "dropped by the VAD" (too little speech) or "dropped by the gate"
	// (not your voice).
	Outcome string `json:"outcome"`
}

// DebugVoice shows how the ears treat each sentence of the audio: the VAD first, then the voice
// print. A sentence that the VAD would drop is shown too, with the outcome that says so. The audio
// is not stored and not transcribed.
func DebugVoice(ctx context.Context, o DebugVoiceOptions, progress func(string)) ([]VoiceDebugSentence, error) {
	say := func(format string, a ...any) {
		if progress != nil {
			progress(fmt.Sprintf(format, a...))
		}
	}
	file := o.VoicePrint
	if file == "" {
		file = DefaultVoicePrintFile()
	}
	p, err := speaker.LoadPrint(file)
	if errors.Is(err, speaker.ErrNoPrint) {
		return nil, fmt.Errorf("there is no voice print at %s: run \"office voice enrol\" first", file)
	}
	if err != nil {
		return nil, err
	}
	vadPath, explicit := o.VADModel, o.VADModel != ""
	if vadPath == "" {
		vadPath = os.Getenv("OFFICE_VAD_MODEL")
		explicit = vadPath != ""
	}
	if vadPath == "" {
		vadPath = filepath.Join(ModelDir(), defaultVADFile)
	}
	if _, err := os.Stat(vadPath); err != nil {
		if explicit {
			return nil, fmt.Errorf("VAD model %s not found", vadPath)
		}
		if err := ensureModel(ctx, vadModel, vadPath, progress); err != nil {
			return nil, err
		}
	}
	spPath := filepath.Join(ModelDir(), speakerModel.file)
	if err := ensureModel(ctx, speakerModel, spPath, progress); err != nil {
		return nil, err
	}
	sm, err := speaker.Load(spPath)
	if err != nil {
		return nil, fmt.Errorf("load the speaker model %s: %w", spPath, err)
	}
	gate := speaker.NewGate(sm, p.Embedding)
	vad, err := newSilero(vadPath, 1)
	if err != nil {
		return nil, err
	}
	defer vad.close()

	var src audio.Source
	srcCtx := ctx
	if o.WAV != "" {
		samples, err := audio.ReadWAV(o.WAV)
		if err != nil {
			return nil, err
		}
		src = &fastWAV{samples: samples}
		say("judging %s", o.WAV)
	} else {
		rec, err := audio.FindRecorder(o.MicDevice)
		if err != nil {
			return nil, err
		}
		secs := o.Seconds
		if secs <= 0 {
			secs = DefaultDebugSeconds
		}
		var stop context.CancelFunc
		srcCtx, stop = context.WithTimeout(ctx, time.Duration(secs)*time.Second)
		defer stop()
		src = &audio.MicSource{Recorder: rec}
		say("Listening to %s for %d seconds. Say short and long sentences, with a pause between them. Nothing is stored.", rec.Label, secs)
	}

	// The segmenter has the limits of the ears, except that it hands over sentences with little
	// speech too: the outcome says that the ears drop them.
	seg := &segmenter{vad: vad, threshold: DefaultVADThreshold, negThresh: DefaultVADThreshold - 0.15,
		endSilence: DefaultEndSilence, turnSilence: DefaultTurnSilence, maxSpeech: 25 * time.Second,
		preRoll: 300 * time.Millisecond}
	frames := make(chan audio.Frame, 64)
	srcErr := make(chan error, 1)
	go func() {
		defer close(frames)
		srcErr <- src.Run(srcCtx, frames, func() bool { return false })
	}()

	var out []VoiceDebugSentence
	var first, last time.Time
	judge := func(s *segment) {
		if s == nil || s.turnEnd {
			return
		}
		v := gate.Judge(s.samples)
		d := VoiceDebugSentence{
			AtMs:      s.speechStart.Sub(first).Milliseconds(),
			AudioMs:   int64(len(s.samples)) * 1000 / audio.SampleRate,
			SpeechMs:  s.speech.Milliseconds(),
			Score:     float64(v.Score),
			DroppedMs: int64(v.ForeignSamples) * 1000 / audio.SampleRate,
			Overlap:   v.Overlap,
		}
		for _, w := range v.Windows {
			d.Windows = append(d.Windows, GateWindow{AtMs: w.AtMs, Score: float64(w.Score)})
		}
		for _, r := range v.Runs {
			d.KeptMs = append(d.KeptMs, [2]int64{int64(r.Start) * 1000 / audio.SampleRate, int64(r.End) * 1000 / audio.SampleRate})
		}
		switch {
		case s.speech < minSentenceSpeech:
			d.Outcome = "dropped by the VAD"
		case len(v.Runs) == 0:
			d.Outcome = "dropped by the gate"
		default:
			d.Outcome = "transcribed"
		}
		out = append(out, d)
	}
	var vadErr error
	for f := range frames {
		if first.IsZero() {
			first = f.At.Add(-audio.FrameDur)
		}
		last = f.At
		segs, err := seg.push(f.Samples, f.At)
		if err != nil {
			vadErr = err
			break
		}
		for _, s := range segs {
			judge(s)
		}
	}
	for range frames {
	}
	if vadErr == nil {
		judge(seg.flush(last))
	}
	if err := errors.Join(vadErr, <-srcErr); err != nil {
		return out, err
	}
	return out, nil
}

// String is the text form of one sentence for the terminal.
func (d VoiceDebugSentence) String() string {
	s := fmt.Sprintf("%5.1f s: %.1f s of audio, %.2f s speech; best %.2f", float64(d.AtMs)/1000, float64(d.AudioMs)/1000,
		float64(d.SpeechMs)/1000, d.Score)
	if d.DroppedMs > 0 {
		s += fmt.Sprintf(", %d ms of another voice", d.DroppedMs)
	}
	if d.Overlap {
		s += ", overlap hint"
	}
	return s + ": " + d.Outcome
}
