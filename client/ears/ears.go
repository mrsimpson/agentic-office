package ears

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mrsimpson/agentic-office/client/ears/audio"
	"github.com/mrsimpson/agentic-office/client/ears/speaker"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"

	"connectrpc.com/connect/v2"

	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
)

// Config says what the ears listen to and which models they use. Empty fields take their
// value from the environment, then from the defaults (see Defaults).
type Config struct {
	// Mic is true for the default microphone. WAV is a file to play instead.
	Mic bool
	WAV string
	// MicDevice is the input that the microphone recorder records: a name, or on macOS an index of
	// the list of ffmpeg. Env OFFICE_MIC_DEVICE. Empty means the default input of the system.
	// OFFICE_MIC_COMMAND wins over it.
	MicDevice string

	// Model is the Whisper model: a name from the catalogue (see Catalogue) or a file in ggml
	// format. Env OFFICE_WHISPER_MODEL. Empty means the best model for the language (see Choose).
	// Prepare sets it to the file.
	Model string
	// Fast chooses the fast model (small) when Model is empty.
	Fast bool
	// VADModel is the Silero VAD model for whisper.cpp. Env OFFICE_VAD_MODEL.
	VADModel string
	// Language is the spoken language, a code or a name: "de", "german", "en", "english" or
	// "auto". Env OFFICE_WHISPER_LANGUAGE. Prepare sets it to the code.
	Language string
	// Threads is the number of CPU threads for Whisper. Env OFFICE_WHISPER_THREADS.
	Threads int
	// EndSilence is the silence that ends a sentence. Env OFFICE_EARS_END_SILENCE.
	EndSilence time.Duration
	// TurnSilence is the silence after the last sentence that ends the participant's turn: the
	// ears then submit turn.end. It must be at least EndSilence. Env OFFICE_EARS_TURN_SILENCE.
	TurnSilence time.Duration
	// VADThreshold is the speech probability from which a window counts as speech.
	// Env OFFICE_VAD_THRESHOLD.
	VADThreshold float64
	// Vocabulary is a file with terms for Whisper's initial prompt, one per line. Empty means
	// DefaultVocabularyFile in the current directory, if it is there.
	Vocabulary string
	// Context adds the previous sentence to the prompt.
	Context bool
	// VoicePrint is the file with the voice print of the owner (dec-voice-print). Env
	// OFFICE_VOICE_PRINT. Empty means DefaultVoicePrintFile, if it is there. With a voice print,
	// the ears transcribe only the parts of a sentence that are the owner's voice.
	VoicePrint string
	// Debug adds a "gate" report for every sentence, with the measurements of the voice print.
	// Env OFFICE_EARS_DEBUG.
	Debug bool
	// NoVoicePrint uses no voice print, also if there is one: the ears then hear everything the
	// microphone hears and need a headset.
	NoVoicePrint bool

	recorder *audio.Recorder
	samples  []float32
	terms    []string
	vocFile  string
	// printFile and speakerFile are the voice print and the speaker model, or empty without one.
	printFile, speakerFile string
}

// Defaults of Config.
const (
	DefaultLanguage     = "de"
	DefaultEndSilence   = 500 * time.Millisecond
	DefaultTurnSilence  = 1800 * time.Millisecond
	DefaultVADThreshold = 0.5
	defaultModelFile    = "ggml-small.bin"
	defaultVADFile      = "ggml-silero-v6.2.0.bin"
)

// DefaultThreads is the default number of Whisper threads: half of the logical CPUs (about the
// physical cores), at least 1 and at most 16. On the 32-thread reference host, the small model
// needs about 0.95 s per sentence with 8 threads and 0.7 s with 12 or 16; 4 threads need 1.5 s.
func DefaultThreads() int { return max(1, min(runtime.NumCPU()/2, 16)) }

// ModelDir is where the ears look for models by default: $XDG_DATA_HOME/agentic-office/models
// (usually ~/.local/share/agentic-office/models).
func ModelDir() string {
	d := os.Getenv("XDG_DATA_HOME")
	if d == "" {
		home, _ := os.UserHomeDir()
		d = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(d, "agentic-office", "models")
}

// Prepare fills empty fields and checks that the models, the WAV file or a recorder are there.
// It chooses the speech model (see Choose) and reads the WAV file. A model of the catalogue that
// is missing is downloaded once (see DownloadModels); progress receives a line per step and may
// be nil. A model file that the user chose with a flag or a variable is never downloaded.
func (c *Config) Prepare(ctx context.Context, progress func(string)) error {
	str := func(v *string, env, def string) bool {
		if *v == "" {
			*v = os.Getenv(env)
		}
		if *v == "" {
			*v = def
			return true
		}
		return false
	}
	choice, err := Choose(c.Model, c.Language, c.Fast)
	if err != nil {
		return err
	}
	if choice.Note != "" && progress != nil {
		progress(choice.Note)
	}
	if err := prepareTranscriber(ctx, choice, progress); err != nil {
		return err
	}
	c.Model, c.Language = choice.Path, choice.Language
	defVAD := str(&c.VADModel, "OFFICE_VAD_MODEL", filepath.Join(ModelDir(), defaultVADFile))
	if c.Threads <= 0 {
		if v := os.Getenv("OFFICE_WHISPER_THREADS"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 {
				return fmt.Errorf("OFFICE_WHISPER_THREADS=%q is not a positive number", v)
			}
			c.Threads = n
		} else {
			c.Threads = DefaultThreads()
		}
	}
	if c.EndSilence <= 0 {
		if v := os.Getenv("OFFICE_EARS_END_SILENCE"); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil || d <= 0 {
				return fmt.Errorf("OFFICE_EARS_END_SILENCE=%q is not a duration such as 500ms", v)
			}
			c.EndSilence = d
		} else {
			c.EndSilence = DefaultEndSilence
		}
	}
	if c.TurnSilence <= 0 {
		if v := os.Getenv("OFFICE_EARS_TURN_SILENCE"); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil || d <= 0 {
				return fmt.Errorf("OFFICE_EARS_TURN_SILENCE=%q is not a duration such as 1.8s", v)
			}
			c.TurnSilence = d
		} else {
			c.TurnSilence = DefaultTurnSilence
		}
	}
	if c.TurnSilence < c.EndSilence {
		return fmt.Errorf("the turn silence (%v) is shorter than the end silence (%v); a turn ends after a sentence",
			c.TurnSilence, c.EndSilence)
	}
	if c.VADThreshold <= 0 {
		if v := os.Getenv("OFFICE_VAD_THRESHOLD"); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f <= 0 || f >= 1 {
				return fmt.Errorf("OFFICE_VAD_THRESHOLD=%q is not a number between 0 and 1", v)
			}
			c.VADThreshold = f
		} else {
			c.VADThreshold = DefaultVADThreshold
		}
	}
	if _, err := os.Stat(c.VADModel); err != nil {
		if !defVAD {
			return fmt.Errorf("VAD model %s not found; set OFFICE_VAD_MODEL or --vad-model to an existing file, "+
				"or unset it to use the default model", c.VADModel)
		}
		if err := ensureModel(ctx, vadModel, c.VADModel, progress); err != nil {
			return err
		}
	}
	c.vocFile = c.Vocabulary
	if c.vocFile == "" {
		c.vocFile = DefaultVocabularyFile
	}
	if c.terms, err = readVocabulary(c.vocFile, c.Vocabulary == ""); err != nil {
		return err
	}
	if c.terms == nil {
		c.vocFile = ""
	}
	if !c.Debug {
		if v := os.Getenv("OFFICE_EARS_DEBUG"); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("OFFICE_EARS_DEBUG=%q is not true or false", v)
			}
			c.Debug = b
		}
	}
	if err := c.prepareVoicePrint(ctx, progress); err != nil {
		return err
	}
	switch {
	case c.Mic == (c.WAV != ""):
		return errors.New("use either the microphone or a WAV file")
	case c.WAV != "":
		s, err := audio.ReadWAV(c.WAV)
		if err != nil {
			return err
		}
		c.samples = s
	default:
		r, err := audio.FindRecorder(c.MicDevice)
		if err != nil {
			return err
		}
		c.recorder = &r
	}
	return nil
}

// DefaultVoicePrintFile is where the voice print of the owner is kept: voiceprint.json in the
// data directory of the ears, next to the models directory.
func DefaultVoicePrintFile() string {
	return filepath.Join(filepath.Dir(ModelDir()), "voiceprint.json")
}

// prepareVoicePrint decides whether the ears use a voice print, and downloads the speaker model
// if it is missing. A print that was asked for by a flag or a variable must exist; the default
// file only counts if it is there.
func (c *Config) prepareVoicePrint(ctx context.Context, progress func(string)) error {
	c.printFile, c.speakerFile = "", ""
	if c.NoVoicePrint {
		return nil
	}
	file, explicit := c.VoicePrint, c.VoicePrint != ""
	if file == "" {
		if file = os.Getenv("OFFICE_VOICE_PRINT"); file != "" {
			explicit = true
		}
	}
	if file == "" {
		file = DefaultVoicePrintFile()
	}
	_, err := speaker.LoadPrint(file)
	switch {
	case errors.Is(err, speaker.ErrNoPrint) && !explicit:
		return nil
	case err != nil:
		return err
	}
	c.printFile = file
	c.speakerFile = filepath.Join(ModelDir(), speakerModel.file)
	return ensureModel(ctx, speakerModel, c.speakerFile, progress)
}

// Ears connect one audio source to one participant in one session.
type Ears struct {
	Config
	// Client submits what the participant said: a member (coreapi.Client) or a guest
	// (coreapi.Guest).
	Client    coreapi.Speaker
	SessionID string
	// Status receives the local status of each utterance: final when Whisper has the text (the
	// command ID is created then), before it is sent.
	Status func(cmdID, text string, s coreapi.Status)
	// Paused reports whether the participant is paused. While it is true, the ears neither
	// capture nor transcribe.
	Paused func() bool
	// Report receives progress and measurements (see Report). May be nil.
	Report func(Report)
	// Names returns the display names of the participants of the session. They go into
	// Whisper's prompt after the vocabulary. May be nil.
	Names func() []string
}

// Report is one line of progress or measurement. Times are in milliseconds.
type Report struct {
	// Type is listening, vocabulary (Whisper's prompt changed), final, sent, turn-end (the
	// turn.end after a turn is submitted), retry (not sent yet, repeating), dropped (the server
	// rejected it for good), skipped (Whisper failed), other-voice (the voice print dropped a
	// sentence or a part of it), gate (with Debug: the measurements of the voice print for every
	// sentence), no-signal (the microphone delivers only silence), signal (sound is back after no-signal), unsent (lost because the ears
	// stopped) or done (the WAV file is over and everything is sent).
	Type      string `json:"type"`
	CommandID string `json:"commandId,omitempty"`
	Text      string `json:"text,omitempty"`
	EventID   uint32 `json:"eventId,omitempty"`

	// SpeechEnd is the end of the last speech window of the sentence.
	SpeechEnd *time.Time `json:"speechEnd,omitempty"`
	// TranscribedAt is when Whisper returned the text (transcribed_at of the event).
	TranscribedAt *time.Time `json:"transcribedAt,omitempty"`
	// SubmittedAt is when the server confirmed the utterance or the turn.end.
	SubmittedAt *time.Time `json:"submittedAt,omitempty"`

	AudioMs             int64 `json:"audioMs,omitempty"`
	WhisperMs           int64 `json:"whisperMs,omitempty"`
	SpeechEndToFinalMs  int64 `json:"speechEndToFinalMs,omitempty"`
	SpeechEndToSubmitMs int64 `json:"speechEndToSubmitMs,omitempty"`
	Attempts            int   `json:"attempts,omitempty"`
	// Overlap is true for a final sentence in which the ears suspect another voice
	// (dec-overlap-hint).
	Overlap bool `json:"overlap,omitempty"`
	// Score is the best similarity of the sentence to the voice print, for type other-voice;
	// DroppedMs is the speech that was dropped.
	Score     float64 `json:"score,omitempty"`
	DroppedMs int64   `json:"droppedMs,omitempty"`
	// VoicePrint is true for type listening when the ears use a voice print.
	VoicePrint bool `json:"voicePrint,omitempty"`
	// For type gate: the similarity of each window to the voice print with the middle of the
	// window in ms from the start of the sentence, the stretches that went to Whisper, and the
	// limits that were used.
	Windows   []GateWindow `json:"windows,omitempty"`
	KeptMs    [][2]int64   `json:"keptMs,omitempty"`
	Threshold float64      `json:"threshold,omitempty"`
	Doubt     float64      `json:"doubt,omitempty"`
	Duplicate bool         `json:"duplicate,omitempty"`
	Queued    int          `json:"queued,omitempty"`
	Error     string       `json:"error,omitempty"`

	// For type listening and no-signal: the device, for example "the microphone (MacBook
	// Pro-Mikrofon)", or the WAV file. For no-signal, AudioMs is the length of the silence.
	Source   string `json:"source,omitempty"`
	Model    string `json:"model,omitempty"`
	Language string `json:"language,omitempty"`
	Threads  int    `json:"threads,omitempty"`

	// For type vocabulary: the terms of the vocabulary file and the names of participants in
	// Whisper's prompt, and how many were cut because the prompt is full.
	VocabularyFile string `json:"vocabularyFile,omitempty"`
	Terms          int    `json:"terms,omitempty"`
	Names          int    `json:"names,omitempty"`
	Cut            int    `json:"cut,omitempty"`
	Prompt         string `json:"prompt,omitempty"`
}

// GateWindow is the similarity of one window of a sentence to the voice print.
type GateWindow struct {
	AtMs  int64   `json:"atMs"`
	Score float64 `json:"score"`
}

// String is the short text form of a report for the terminal.
func (r Report) String() string {
	switch r.Type {
	case "listening":
		s := fmt.Sprintf("listening to %s (model %s, language %s, %d threads)", r.Source, filepath.Base(r.Model), r.Language, r.Threads)
		if r.VoicePrint {
			s += "; only your voice, by your voice print"
		}
		return s
	case "gate":
		var w, k []string
		for _, x := range r.Windows {
			w = append(w, fmt.Sprintf("%.2f", x.Score))
		}
		for _, x := range r.KeptMs {
			k = append(k, fmt.Sprintf("%.1f-%.1f s", float64(x[0])/1000, float64(x[1])/1000))
		}
		kept := "nothing kept"
		if len(k) > 0 {
			kept = "kept " + strings.Join(k, ", ")
		}
		s := fmt.Sprintf("gate: best %.2f, windows [%s], %s, dropped %d ms (owner from %.2f, doubt below %.2f)",
			r.Score, strings.Join(w, " "), kept, r.DroppedMs, r.Threshold, r.Doubt)
		if r.Overlap {
			s += ", overlap"
		}
		return s
	case "other-voice":
		return fmt.Sprintf("not your voice: dropped %d ms of speech (best match %.2f)", r.DroppedMs, r.Score)
	case "vocabulary":
		s := fmt.Sprintf("vocabulary: %d terms and %d names in the prompt", r.Terms, r.Names)
		if r.VocabularyFile != "" {
			s += " (terms from " + r.VocabularyFile + ")"
		}
		if r.Cut > 0 {
			s += fmt.Sprintf("; %d cut, the prompt is full", r.Cut)
		}
		return s
	case "final":
		s := fmt.Sprintf("final after %d ms (whisper %d ms for %d ms of audio)", r.SpeechEndToFinalMs, r.WhisperMs, r.AudioMs)
		if r.Overlap {
			s += "; another voice may be in it"
		}
		return s
	case "sent":
		return fmt.Sprintf("sent #%d %d ms after the end of speech (attempts %d)", r.EventID, r.SpeechEndToSubmitMs, r.Attempts)
	case "turn-end":
		return fmt.Sprintf("turn end #%d sent %d ms after the end of speech (attempts %d)", r.EventID, r.SpeechEndToSubmitMs, r.Attempts)
	case "retry":
		return fmt.Sprintf("not sent yet, %d queued, retrying: %s", r.Queued, r.Error)
	case "dropped":
		return fmt.Sprintf("dropped %q: %s", r.Text, r.Error)
	case "skipped":
		return "skipped a sentence: " + r.Error
	case "no-signal":
		return fmt.Sprintf("no signal from %s for %d s: it delivers only silence. Check the input (--mic-device NAME, "+
			"see \"office help ears\") and, on macOS, the microphone permission of your terminal", r.Source, r.AudioMs/1000)
	case "signal":
		return fmt.Sprintf("sound from %s is back", r.Source)
	case "unsent":
		return fmt.Sprintf("%d sentences or turn ends were not sent because the ears stopped", r.Queued)
	case "done":
		return "the audio has ended; all sentences are sent"
	}
	return r.Type
}

// utterance is an item of the queue: a sentence, or the end of a turn (turnEnd, no text).
type utterance struct {
	cmdID, text   string
	speechEnd     time.Time
	transcribedAt time.Time
	turnEnd       bool
	// overlap is the hint that another voice may be in the sentence (dec-overlap-hint).
	overlap bool
	// pauses is the number of pauses when the turn of a turn.end began.
	pauses uint64
}

// pauses counts the pauses of the participant. Every stage of the ears looks at it, and so does
// a ticker: a source drops its frames while paused, so the stage that reads the frames may see no
// frame of a short pause at all.
type pauses struct {
	paused func() bool
	mu     sync.Mutex
	was    bool
	n      uint64
}

// observe returns the number of pauses that have begun so far and whether the participant is
// paused now.
func (p *pauses) observe() (uint64, bool) {
	now := p.paused()
	p.mu.Lock()
	defer p.mu.Unlock()
	if now && !p.was {
		p.n++
	}
	p.was = now
	return p.n, now
}

// watch observes the pauses every 20 ms until ctx ends.
func (p *pauses) watch(ctx context.Context) {
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.observe()
		}
	}
}

// Silence warnings: the microphone counts as dead when it delivers digital silence (every sample
// at most one step above zero) for noSignalAfter. A working microphone always has some noise. The
// warning comes once, and again after every noSignalRepeat of continued silence. The time is the
// length of the audio, not the wall clock, so a recorder that runs ahead of real time is judged the
// same way.
const (
	noSignalAfter  = 5 * time.Second
	noSignalRepeat = 60 * time.Second
	// deadLevel is the highest absolute sample value that still counts as silence: 2/32768.
	deadLevel = 2.0 / 32768
)

// silence measures how long the audio has been dead.
type silence struct {
	dead   time.Duration // length of the current run of dead frames
	next   time.Duration // the run length at which the next warning is due
	warned bool          // a no-signal report is open: no sound has come since
}

// pause forgets the current run, for a pause. An open warning stays open until sound returns.
func (s *silence) pause() { s.dead, s.next = 0, 0 }

// observe takes one frame. It returns "no-signal" with the length of the dead run when a warning
// is due, "signal" when sound returns after a warning, and "" otherwise.
func (s *silence) observe(samples []float32) (string, time.Duration) {
	for _, v := range samples {
		if v > deadLevel || v < -deadLevel {
			back := s.warned
			*s = silence{}
			if back {
				return "signal", 0
			}
			return "", 0
		}
	}
	if s.next == 0 {
		s.next = noSignalAfter
	}
	s.dead += audio.FrameDur
	if s.dead < s.next {
		return "", 0
	}
	s.next += noSignalRepeat
	s.warned = true
	return "no-signal", s.dead
}

// Run captures, transcribes and sends until ctx ends or the audio is over. At the end of a WAV
// file it waits until every utterance is sent. Call Prepare first.
func (e *Ears) Run(ctx context.Context) error {
	if e.samples == nil && e.recorder == nil {
		if err := e.Prepare(ctx, nil); err != nil {
			return err
		}
	}
	report := func(r Report) {
		if e.Report != nil {
			e.Report(r)
		}
	}
	tr, err := newTranscriber(e.Model, e.Language, e.Threads)
	if err != nil {
		return fmt.Errorf("load Whisper model %s: %w", e.Model, err)
	}
	defer tr.close()
	vad, err := newSilero(e.VADModel, 1)
	if err != nil {
		return err
	}
	defer vad.close()
	seg := &segmenter{vad: vad, threshold: float32(e.VADThreshold), negThresh: float32(max(e.VADThreshold-0.15, 0.01)),
		endSilence: e.EndSilence, turnSilence: max(e.TurnSilence, e.EndSilence), minSpeech: 250 * time.Millisecond, maxSpeech: 25 * time.Second, preRoll: 300 * time.Millisecond}

	var src audio.Source
	name := "the microphone"
	if e.WAV != "" {
		src, name = &audio.WAVSource{Samples: e.samples}, e.WAV
	} else {
		src, name = &audio.MicSource{Recorder: *e.recorder}, e.recorder.Label
	}

	frames := make(chan audio.Frame, 64)
	segs := make(chan *segment, 16)
	queue := newQueue()
	srcErr := make(chan error, 1)
	sendErr := make(chan error, 1)
	var wg sync.WaitGroup

	srcCtx, stopSrc := context.WithCancel(ctx)
	defer stopSrc()
	var gate *speaker.Gate
	if e.printFile != "" {
		p, err := speaker.LoadPrint(e.printFile)
		if err != nil {
			return err
		}
		sm, err := speaker.Load(e.speakerFile)
		if err != nil {
			return fmt.Errorf("load the speaker model %s: %w", e.speakerFile, err)
		}
		gate = speaker.NewGate(sm, p.Embedding)
	}
	report(Report{Type: "listening", Source: name, Model: e.Model, Language: e.Language, Threads: e.Threads, VoicePrint: gate != nil})
	names := func() []string {
		if e.Names == nil {
			return nil
		}
		return e.Names()
	}
	// setPrompt sets Whisper's prompt before a sentence and reports the vocabulary when it
	// changed. The previous sentence (--context) does not count as a change.
	first, reported, current := true, "", ""
	setPrompt := func(prev string) {
		v := buildPrompt(e.terms, names(), "")
		if first || v.text != reported {
			first, reported = false, v.text
			report(Report{Type: "vocabulary", VocabularyFile: e.vocFile, Terms: v.terms, Names: v.names, Cut: v.cut, Prompt: v.text})
		}
		p := v
		if e.Context {
			p = buildPrompt(e.terms, names(), prev)
		}
		if p.text != current {
			current = p.text
			tr.setPrompt(p.text)
		}
	}
	setPrompt("")
	ps := &pauses{paused: e.Paused}
	pctx, stopPauses := context.WithCancel(ctx)
	defer stopPauses()
	go ps.watch(pctx)
	go func() {
		defer close(frames)
		srcErr <- src.Run(srcCtx, frames, e.Paused)
	}()
	go func() { sendErr <- e.send(ctx, queue, ps, report) }()

	// Transcription: one sentence after the other.
	wg.Add(1)
	go func() {
		defer wg.Done()
		prev := ""
		// spoke is true when a sentence of the current turn is in the queue; turn is the number of
		// pauses when it was put there. A pause ends the turn without turn.end.
		spoke, turn := false, uint64(0)
		for s := range segs {
			n, paused := ps.observe()
			if paused || n != turn {
				spoke = false
			}
			if paused {
				continue // paused before the sentence was transcribed: never transcribe it
			}
			if s.turnEnd {
				// One turn.end per turn, and only after a sentence that is in the queue.
				if spoke {
					spoke = false
					queue.push(utterance{cmdID: coreapi.NewCommandID(), speechEnd: s.speechEnd, turnEnd: true, pauses: turn})
				}
				continue
			}
			// With a voice print, only the stretches of the owner's voice go to Whisper. Each
			// stretch is its own sentence; all of them carry the hint when another voice was
			// heard in the sentence (dec-voice-print, dec-overlap-hint).
			parts, overlap := [][]float32{s.samples}, false
			if gate != nil {
				v := gate.Judge(s.samples)
				dropped := int64(v.ForeignSamples) * 1000 / audio.SampleRate
				if e.Debug {
					g := Report{Type: "gate", AudioMs: int64(len(s.samples)) * 1000 / audio.SampleRate, Score: float64(v.Score),
						DroppedMs: dropped, Overlap: v.Overlap, Threshold: speaker.Threshold, Doubt: speaker.Doubt}
					for _, w := range v.Windows {
						g.Windows = append(g.Windows, GateWindow{AtMs: w.AtMs, Score: float64(w.Score)})
					}
					for _, r := range v.Runs {
						g.KeptMs = append(g.KeptMs, [2]int64{int64(r.Start) * 1000 / audio.SampleRate, int64(r.End) * 1000 / audio.SampleRate})
					}
					report(g)
				}
				if dropped > 0 || len(v.Runs) == 0 {
					report(Report{Type: "other-voice", Score: float64(v.Score), DroppedMs: dropped})
				}
				parts, overlap = nil, v.Overlap
				for _, r := range v.Runs {
					parts = append(parts, s.samples[r.Start:r.End])
				}
			}
			for _, samples := range parts {
				setPrompt(prev)
				start := time.Now()
				text, err := tr.transcribe(samples)
				done := time.Now()
				if err != nil {
					report(Report{Type: "skipped", Error: "whisper: " + err.Error()})
					continue
				}
				if text == "" {
					continue
				}
				if n, paused = ps.observe(); paused {
					spoke = false
					break
				}
				prev = text
				u := utterance{cmdID: coreapi.NewCommandID(), text: text, speechEnd: s.speechEnd, transcribedAt: done, overlap: overlap}
				e.Status(u.cmdID, u.text, coreapi.StatusFinal)
				report(Report{Type: "final", CommandID: u.cmdID, Text: text, SpeechEnd: &u.speechEnd, TranscribedAt: &u.transcribedAt,
					AudioMs: int64(len(samples)) * 1000 / audio.SampleRate, WhisperMs: done.Sub(start).Milliseconds(),
					SpeechEndToFinalMs: done.Sub(s.speechEnd).Milliseconds(), Overlap: overlap})
				queue.push(u)
				spoke, turn = true, n
			}
		}
	}()

	// Voice activity detection on the stream of frames.
	var last time.Time
	seen, _ := ps.observe()
	var vadErr error
	sil := &silence{}
	for f := range frames {
		n, paused := ps.observe()
		if n != seen {
			// Forget what was heard before the pause and the open turn; start fresh after it.
			seg.drop()
			sil.pause()
			seen = n
		}
		if paused {
			continue
		}
		last = f.At
		if e.WAV == "" {
			switch typ, d := sil.observe(f.Samples); typ {
			case "no-signal":
				report(Report{Type: "no-signal", Source: name, AudioMs: d.Milliseconds()})
			case "signal":
				report(Report{Type: "signal", Source: name})
			}
		}
		out, err := seg.push(f.Samples, f.At)
		if err != nil {
			vadErr = err
			stopSrc()
			break
		}
		for _, s := range out {
			segs <- s
		}
	}
	for range frames {
	}
	if s := seg.flush(last); s != nil && vadErr == nil && ctx.Err() == nil {
		segs <- s
	}
	close(segs)
	wg.Wait()
	queue.close()
	err = errors.Join(vadErr, <-srcErr, <-sendErr)
	if err != nil || ctx.Err() != nil {
		return err
	}
	report(Report{Type: "done"})
	return nil
}

// send submits the utterances and the ends of turns in order. A failed submit is repeated with
// the same command ID until it works, so a network drop neither loses nor duplicates an
// utterance or a turn.end (dec-idempotent-commands). Errors that a repeat cannot fix drop it.
func (e *Ears) send(ctx context.Context, q *queue, ps *pauses, report func(Report)) error {
	// stopped reports the utterances that are lost because the ears stop before they are sent.
	stopped := func(current int) error {
		if n := q.len() + current; n > 0 {
			report(Report{Type: "unsent", Queued: n})
		}
		return nil
	}
	for {
		u, ok := q.next(ctx)
		if !ok {
			return stopped(0)
		}
		if n, paused := ps.observe(); u.turnEnd && (paused || n != u.pauses) {
			continue // no signal while paused; a pause has ended the turn
		}
		backoff := 100 * time.Millisecond
		for attempt := 1; ; attempt++ {
			actx, cancel := context.WithTimeout(ctx, 10*time.Second)
			res, err := e.submit(actx, u)
			cancel()
			if err == nil {
				at := time.Now()
				r := Report{Type: "sent", CommandID: u.cmdID, EventID: res.GetEvent().GetId(), SpeechEnd: &u.speechEnd,
					TranscribedAt: &u.transcribedAt, SubmittedAt: &at, SpeechEndToSubmitMs: at.Sub(u.speechEnd).Milliseconds(),
					Attempts: attempt, Duplicate: res.GetDuplicate()}
				if u.turnEnd {
					r.Type, r.TranscribedAt = "turn-end", nil
				}
				report(r)
				break
			}
			if ctx.Err() != nil {
				return stopped(1)
			}
			if permanent(err) {
				report(Report{Type: "dropped", CommandID: u.cmdID, Text: u.text, Error: err.Error()})
				break
			}
			if attempt == 1 || attempt%10 == 0 {
				report(Report{Type: "retry", CommandID: u.cmdID, Attempts: attempt, Queued: q.len() + 1, Error: err.Error()})
			}
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return stopped(1)
			}
			backoff = min(backoff*2, time.Second)
		}
	}
}

// result is the part of a command result that the ears report.
type result interface {
	GetEvent() *sessionstreamv1.Event
	GetDuplicate() bool
}

// submit submits one item of the queue under its command ID: an utterance with modality voice,
// or the turn.end of the participant.
func (e *Ears) submit(ctx context.Context, u utterance) (result, error) {
	if u.turnEnd {
		return e.Client.SubmitTurnEnd(ctx, e.SessionID, u.cmdID, "")
	}
	return e.Client.SubmitUtterance(ctx, e.SessionID, u.cmdID, u.text, sessionstreamv1.Modality_MODALITY_VOICE, u.transcribedAt, u.overlap)
}

// permanent is true for errors that a repeat of the same command cannot fix.
func permanent(err error) bool {
	switch connect.CodeOf(err) {
	case connect.CodeInvalidArgument, connect.CodePermissionDenied, connect.CodeFailedPrecondition,
		connect.CodeNotFound, connect.CodeAlreadyExists:
		return true
	}
	return false
}

// queue is the local, ordered queue of utterances that are not sent yet. It holds text only.
type queue struct {
	mu     sync.Mutex
	items  []utterance
	closed bool
	wake   chan struct{}
}

func newQueue() *queue { return &queue{wake: make(chan struct{}, 1)} }

func (q *queue) push(u utterance) {
	q.mu.Lock()
	q.items = append(q.items, u)
	q.mu.Unlock()
	q.signal()
}

func (q *queue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.signal()
}

func (q *queue) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *queue) len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}

// next returns the oldest utterance, waiting for one. It returns false when the queue is closed
// and empty, or ctx ends.
func (q *queue) next(ctx context.Context) (utterance, bool) {
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			u := q.items[0]
			q.items = q.items[1:]
			q.mu.Unlock()
			return u, true
		}
		closed := q.closed
		q.mu.Unlock()
		if closed {
			return utterance{}, false
		}
		select {
		case <-q.wake:
		case <-ctx.Done():
			return utterance{}, false
		}
	}
}
