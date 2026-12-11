package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	"github.com/mrsimpson/agentic-office/client/replicator/control"
	"github.com/mrsimpson/agentic-office/client/replicator/locallog"

	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
)

// errEarsNotImplemented is returned by join --mic and --wav in a build without the ears.
var errEarsNotImplemented = errors.New("--mic and --wav need the ears, which are not built in; join without them")

// EarsOptions tell the ears what to listen to. Empty fields mean the environment or the default
// of the ears.
type EarsOptions struct {
	// Mic is true for the microphone.
	Mic bool
	// MicDevice is the input to record: a name, or on macOS an index. Empty means
	// OFFICE_MIC_DEVICE, then the default input of the system.
	MicDevice string
	// WAV is a WAV file to play instead of the microphone.
	WAV string
	// Model is a name from the model catalogue or the path of a Whisper model. VADModel is the
	// path of the VAD model.
	Model, VADModel string
	// Fast chooses the fast Whisper model when Model is empty.
	Fast bool
	// Language is the spoken language, a code or a name, for example "de" or "german".
	Language string
	// Threads is the number of Whisper threads.
	Threads int
	// EndSilence is the silence that ends a sentence.
	EndSilence time.Duration
	// TurnSilence is the silence after the last sentence that ends the turn (turn.end).
	TurnSilence time.Duration
	// Vocabulary is a file with terms for Whisper's prompt. Empty means .office/vocabulary.txt
	// in the current directory, if it is there.
	Vocabulary string
	// Context adds the previous sentence to Whisper's prompt.
	Context bool
	// VoicePrint is the voice print file; NoVoicePrint turns the voice print off.
	VoicePrint   string
	NoVoicePrint bool
	// Debug makes the ears report the measurements of the voice print for every sentence.
	Debug bool
	// Names returns the display names of the participants of the session, for Whisper's prompt.
	// Set by the CLI from the local log.
	Names func() []string
	// Signal tells the session view whether the microphone delivers sound: false when it delivers
	// only silence, true when sound is back. source names the device. May be nil.
	Signal func(ok bool, source string)
	// Report prints progress and measurements of the ears: text is the short form for the
	// terminal, fields the form for --json. Set by the CLI.
	Report func(text string, fields any)
}

// CheckEars is called before join --mic or --wav. It checks the options (models, WAV file,
// recorder), so that a join does not mark the participant as captured when the ears cannot
// start. It downloads a missing default model and reports each step to progress. Nil means no
// check.
var CheckEars func(ctx context.Context, opts *EarsOptions, progress func(string)) error

// ModelOptions choose a speech model as join does: a name from the catalogue or a file, else
// --fast, else the best model for the language.
type ModelOptions struct {
	Name, Language string
	Fast           bool
}

// DownloadModels is the hook for "office models download": it downloads the chosen speech model
// and the VAD model if they are missing and reports each step to progress. Nil means the ears are
// not built in.
var DownloadModels func(ctx context.Context, o ModelOptions, progress func(string)) error

// ModelList is the result of "office models list".
type ModelList struct {
	// Models are the models of the catalogue, as JSON objects with name, file, sizeBytes,
	// languages, about, downloaded and selected.
	Models []ModelEntry `json:"models"`
	// Selected is the speech model that join would use with the same options: a name, or a file.
	Selected string `json:"selected"`
	// Language is the Whisper code of the language.
	Language string `json:"language"`
	// Note says why another model than the best one for the language is selected.
	Note string `json:"note,omitempty"`
}

// ModelEntry is one model of the catalogue.
type ModelEntry struct {
	Name       string   `json:"name"`
	File       string   `json:"file"`
	SizeBytes  int64    `json:"sizeBytes"`
	Languages  []string `json:"languages,omitempty"`
	About      string   `json:"about"`
	Downloaded bool     `json:"downloaded"`
	Selected   bool     `json:"selected"`
}

// ListModels is the hook for "office models list". Nil means the ears are not built in.
var ListModels func(o ModelOptions) (ModelList, error)

// StartEars is the hook for the ears (client/ears). It runs until ctx ends or the audio is over.
// c is the participant who speaks: a member or a guest.
// It submits final utterances with c.SubmitUtterance under a command ID it creates, and reports
// the local status of each utterance (partial, final) to status before it sends it. After the
// turn silence it submits turn.end with c.SubmitTurnEnd. It must not transcribe or signal while
// paused() is true. Nil means the ears are not built in.
var StartEars func(ctx context.Context, c coreapi.Speaker, sessionID string, opts EarsOptions,
	status func(cmdID, text string, s coreapi.Status), paused func() bool) error

// VoiceOptions tell the voice what to speak (client/voice).
type VoiceOptions struct {
	// Log is the local session log; Self is the participant of the owner; JoinEventID is the ID of
	// the join event: what the log holds up to it is history and is not spoken.
	Log         string
	Self        string
	JoinEventID uint32
	// Voice is the name of the voice of the speech program. Empty means the default voice of the
	// system.
	Voice string
	// Command replaces the speech program of the system (speak.command). Empty means the program
	// of the system.
	Command []string
	// Speaking is set to true while the speech runs. The ears do not capture then, so that the
	// microphone does not hear the loudspeaker. It is a local signal and no pause event.
	Speaking *atomic.Bool
	// Report prints a problem of the speech. Set by the CLI.
	Report func(text string)
}

// CheckVoice is called before join --speak. It looks for a speech program, so that a join fails
// at once with a clear error when there is none. Nil means the voice is not built in.
var CheckVoice func(voice string, command []string) error

// StartVoice is the hook for the voice (client/voice). It speaks the text of agent utterances
// of the local log until ctx ends, the session ends or the owner leaves.
var StartVoice func(ctx context.Context, o VoiceOptions) error

// speakOptions are the options --speak and --voice of join.
type speakOptions struct {
	on      bool
	voice   string
	command []string
}

// voiceLine is how a problem of the speech is printed.
func (e *env) voiceLine(text string) {
	e.progress("voice: " + strings.ReplaceAll(text, "\n", " "))
}

// startVoice runs the voice of a join with --speak in the background and returns the function
// that the ears use as their pause: the pause of the participant, or the speech.
func startVoice(ctx context.Context, j *coreapi.Joined, sp speakOptions, report func(string), paused func() bool) func() bool {
	if !sp.on {
		return paused
	}
	speaking := new(atomic.Bool)
	go func() {
		err := StartVoice(ctx, VoiceOptions{Log: j.Paths.Log, Self: j.ParticipantID, JoinEventID: j.Result.GetEvent().GetId(),
			Voice: sp.voice, Command: sp.command, Speaking: speaking, Report: report})
		if err != nil && ctx.Err() == nil {
			report(err.Error())
		}
	}()
	return func() bool { return paused() || speaking.Load() }
}

func cmdJoin(e *env, fs *flag.FlagSet) func([]string) error {
	name := fs.String("name", "", "display name in this session (default: the registered name); a guest with an invitation link must give it")
	fg := fs.Bool("foreground", false, "stay in the foreground; the replicator stops when this process ends")
	mic := fs.Bool("mic", false, "transcribe the microphone")
	wav := fs.String("wav", "", "like --mic, but play a WAV file in real time")
	var eo EarsOptions
	fs.StringVar(&eo.MicDevice, "mic-device", "", "input for --mic: a device name (on macOS also an index of the ffmpeg list); "+
		"env OFFICE_MIC_DEVICE, default the input of the system")
	fs.StringVar(&eo.Model, "model", "", "Whisper model for --mic/--wav: a name of \"office models list\" or a file (env OFFICE_WHISPER_MODEL)")
	fs.BoolVar(&eo.Fast, "fast", false, "use the fast Whisper model small instead of the best one for the language")
	fs.StringVar(&eo.VADModel, "vad-model", "", "Silero VAD model for --mic/--wav (env OFFICE_VAD_MODEL)")
	fs.StringVar(&eo.Language, "language", "", "spoken language for --mic/--wav, a code or a name such as de, german, en, english "+
		"(env OFFICE_WHISPER_LANGUAGE, default de)")
	fs.IntVar(&eo.Threads, "threads", 0, "Whisper threads for --mic/--wav (env OFFICE_WHISPER_THREADS)")
	fs.DurationVar(&eo.EndSilence, "end-silence", 0, "silence that ends a sentence (env OFFICE_EARS_END_SILENCE, default 500ms)")
	fs.DurationVar(&eo.TurnSilence, "turn-silence", 0, "silence after the last sentence that ends your turn and sends turn.end "+
		"(env OFFICE_EARS_TURN_SILENCE, default 1.8s)")
	fs.StringVar(&eo.Vocabulary, "vocabulary", "", "file with terms for Whisper, one per line (default .office/vocabulary.txt, if it is there)")
	fs.BoolVar(&eo.Context, "context", false, "give Whisper the previous sentence as context")
	fs.StringVar(&eo.VoicePrint, "voice-print", "", "voice print file (env OFFICE_VOICE_PRINT, default <data dir>/voiceprint.json, if it is there)")
	fs.BoolVar(&eo.Debug, "debug", false, "report the measurements of the voice print for every sentence (env OFFICE_EARS_DEBUG)")
	fs.BoolVar(&eo.NoVoicePrint, "no-voice-print", false, "ignore the voice print: the ears then need a headset")
	speak := fs.Bool("speak", false, "speak the text of agent utterances aloud on this computer (settings: speak.voice, speak.command); "+
		"the ears do not capture while it speaks")
	voice := fs.String("voice", "", "voice of the speech program for --speak (key speak.voice, default the voice of the system)")
	noView := fs.Bool("no-view", false, "at a terminal: do not show the session view; join returns at once, as it does for a script")
	noBrowser := fs.Bool("no-browser", false, "as a guest: do not open the stage in the browser (it opens only when a person is at the terminal)")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("usage: office meeting join <session | link for a guest> [--name N] [--foreground] [--no-view] [--no-browser] [--mic [--mic-device NAME] | --wav FILE] " +
				"[--language L] [--fast] [--model NAME|FILE] [--vocabulary FILE] [--context] [--vad-model F] [--threads N] " +
				"[--end-silence D] [--turn-silence D] [--voice-print FILE | --no-voice-print] [--debug] [--speak [--voice NAME]]")
		}
		// A link for a guest instead of a session: an invitation, or the command that the page of
		// the meeting shows to an admitted guest (dec-guest-access).
		inv, invErr := coreapi.ParseInvitation(args[0])
		isGuest := invErr == nil
		if !isGuest && (strings.HasPrefix(args[0], "https://") || strings.HasPrefix(args[0], "http://")) {
			return usagef("%q is no link for a guest: it must have the form https://<hub>/guest/<session>?code=... ; "+
				"copy the whole link, in quotes", args[0])
		}
		sid := args[0]
		ears := *mic || *wav != ""
		if *mic && *wav != "" {
			return usagef("use --mic or --wav, not both")
		}
		if ears && StartEars == nil {
			return errEarsNotImplemented
		}
		sp := speakOptions{on: *speak, voice: *voice}
		if !sp.on && sp.voice != "" {
			return usagef("--voice needs --speak")
		}
		if sp.on {
			if StartVoice == nil || CheckVoice == nil {
				return errors.New("--speak needs the voice, which is not built in; join without it")
			}
			if isGuest {
				return usagef("--speak is not available for a guest: a guest has no local log to follow")
			}
			start, err := os.Getwd()
			if err != nil {
				return err
			}
			cfg, _, err := loadConfig(start)
			if err != nil {
				return err
			}
			if sp.voice == "" {
				sp.voice = cfg.str(keySpeakVoice)
			}
			sp.command = cfg.list(keySpeakCmd)
			if err := CheckVoice(sp.voice, sp.command); err != nil {
				return err
			}
		}
		if eo.VoicePrint != "" && eo.NoVoicePrint {
			return usagef("use --voice-print or --no-voice-print, not both")
		}
		eo.Mic, eo.WAV = *mic, *wav
		if ears && CheckEars != nil {
			if err := CheckEars(e.ctx, &eo, e.progress); err != nil {
				return err
			}
		}
		if isGuest {
			return e.joinAsGuest(inv, *name, *noBrowser, ears, *fg, eo)
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		j, err := c.Join(e.ctx, sid, coreapi.JoinOptions{DisplayName: *name, Captured: ears})
		if err != nil {
			return err
		}
		// A person at a terminal gets the session view (dec-gateway-cli). Scripts and pipes get
		// lines, and --json always does. So does an agent, also when its harness gives it a
		// terminal: nobody reads the view there.
		agent := j.Result.GetEvent().GetParticipantJoined().GetKind() == sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT
		view := !e.json && !*noView && !agent && e.atTerminal()
		rep, err := startReplicator(e, j, *fg || ears || sp.on || view, view)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"sessionId": j.SessionID, "participantId": j.ParticipantID, "logPath": j.Paths.Log,
				"replicatorPid": rep.pid, "event": eventJSON(j.Result.GetEvent()), "duplicate": j.Result.GetDuplicate()})
		} else {
			// Stdout stays the path of the log, so that LOG=$(office meeting join ...) works.
			fmt.Fprintln(e.stdout, j.Paths.Log)
		}
		switch {
		case view:
			return runSessionTUI(e, c, j, eo, ears, sp, rep)
		case *fg || ears || sp.on:
			return runGateway(e, c, j, eo, ears, sp, rep)
		}
		return nil
	}
}

// joinAsGuest joins a session as a guest (dec-guest-access). With an invitation link, the guest
// gives a name and waits here until a human member admits them. With the link of the command that
// the page of the meeting shows, the guest is admitted already. The guest has no key, no local log
// and no replicator; the token lives in this process, so the guest leaves when it ends. With the
// ears, the gateway view runs; without them, the command stays until the guest leaves with
// Ctrl+C, is removed, or the session ends.
func (e *env) joinAsGuest(inv coreapi.Invitation, name string, noBrowser, ears, foreground bool, eo EarsOptions) error {
	if DialGuest == nil {
		return errors.New("no client core: the wiring of the participant client sets cli.DialGuest")
	}
	if !inv.Admitted() && strings.TrimSpace(name) == "" {
		return usagef("give your name with --name: a member of the meeting sees it and lets you in")
	}
	// The code of the link works once. Everything that can fail on this computer was checked
	// before: the options and the models of the ears.
	g, err := DialGuest(e.ctx, coreapi.GuestConfig{Invitation: inv, DisplayName: name, CACert: e.cfg.CACert})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	admitted := make(chan struct{})
	type end struct {
		last coreapi.Admission
		err  error
	}
	ended := make(chan end, 1)
	go func() {
		var once sync.Once
		last, err := g.Admission(ctx, func(a coreapi.Admission) {
			switch a {
			case coreapi.AdmissionWaiting:
				e.progress(fmt.Sprintf("waiting room of %s: a member of the meeting sees the name %q and lets you in", g.SessionID(), g.DisplayName()))
			case coreapi.AdmissionAdmitted:
				once.Do(func() { close(admitted) })
			}
		})
		ended <- end{last, err}
	}()
	refused := func(x end) error {
		switch x.last {
		case coreapi.AdmissionSentAway:
			return errors.New("a member of the meeting did not let you in")
		case coreapi.AdmissionRemoved:
			return errors.New("a member of the meeting removed you from the meeting")
		case coreapi.AdmissionEnded:
			return errors.New("the meeting has ended")
		}
		if x.err != nil && e.ctx.Err() == nil {
			return x.err
		}
		return nil
	}
	select {
	case <-admitted:
	case x := <-ended:
		if err := refused(x); err != nil {
			return err
		}
		return e.ctx.Err()
	}
	res, err := g.Join(ctx, ears)
	if err != nil {
		return err
	}
	// The guest leaves when this process ends: nothing else holds the token.
	left := false
	defer func() {
		if left {
			return
		}
		lctx, lcancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer lcancel()
		_, _ = g.Leave(lctx)
	}()
	// A guest who came with the command of the page has the stage open there. A guest who came
	// with the invitation link gets the stage now: in the browser when a person is at the terminal,
	// else as a link on stderr.
	stageURL := ""
	if !inv.Admitted() {
		if stageURL, err = g.StageLink(ctx); err != nil {
			e.progress(fmt.Sprintf("no stage link: %v", err))
		}
	}
	if e.json {
		out := map[string]any{"sessionId": g.SessionID(), "participantId": g.ParticipantID(), "displayName": g.DisplayName(), "guest": true,
			"event": eventJSON(res.GetEvent()), "duplicate": res.GetDuplicate()}
		if stageURL != "" {
			out["stageUrl"] = stageURL
		}
		e.printJSON(out)
	} else {
		fmt.Fprintf(e.stderr, "joined %s as %s (guest); Ctrl+C leaves\n", g.SessionID(), g.DisplayName())
	}
	if stageURL != "" {
		opened := false
		if !noBrowser && e.interactive() {
			if err := openBrowser(stageURL); err != nil {
				e.progress(fmt.Sprintf("could not open the stage in the browser: %v", err))
			} else {
				opened = true
			}
		}
		if !opened && !e.json {
			fmt.Fprintf(e.stderr, "stage: %s\n", stageURL)
		}
	}
	over := func(x end) error {
		left = x.last.Final()
		if x.last == coreapi.AdmissionEnded {
			e.progress("the meeting has ended")
			return nil
		}
		return refused(x)
	}
	if !ears {
		// Without a microphone the guest types on the stage. The command stays, because the guest
		// is in the meeting only while it runs.
		select {
		case x := <-ended:
			return over(x)
		case <-e.ctx.Done():
			return nil
		}
	}
	local := make(chan localStatus, 64)
	gw := &gatewayView{e: e, guest: g, sid: g.SessionID(), pid: g.ParticipantID(), local: local}
	eo.Report = gw.earsReport
	// A guest reads no log, so the ears of a guest get no names for the prompt of Whisper.
	earsErr := make(chan error, 1)
	go func() {
		err := StartEars(ctx, g, g.SessionID(), eo, func(cmdID, text string, s coreapi.Status) {
			select {
			case local <- localStatus{cmdID, text, s}:
			case <-ctx.Done():
			}
		}, gw.paused.Load)
		if err != nil && ctx.Err() == nil {
			earsErr <- fmt.Errorf("ears: %w", err)
			cancel()
		}
	}()
	err = gw.run(ctx)
	select {
	case x := <-ended:
		if oerr := over(x); oerr != nil {
			return oerr
		}
	default:
	}
	cancel()
	select {
	case eerr := <-earsErr:
		return eerr
	default:
	}
	return err
}

// runGateway runs the gateway view in the foreground: the line output of join --foreground,
// --mic and --wav without a terminal or with --json. With ears it also runs the ears; the view
// stays when the audio of a WAV file is over. It ends with q, with the session, when the
// participant leaves, or when the replicator stops. If the ears fail, join stops with their error.
func runGateway(e *env, c coreapi.Client, j *coreapi.Joined, opts EarsOptions, ears bool, sp speakOptions, rep *replicatorProc) error {
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	gw := &gatewayView{e: e, c: c, sid: j.SessionID, pid: j.ParticipantID, log: j.Paths.Log, joinEventID: j.Result.GetEvent().GetId()}
	earsErr := make(chan error, 1)
	if ears {
		local := make(chan localStatus, 64)
		gw.local = local
		opts.Report = gw.earsReport
		opts.Names = followNames(ctx, j.Paths.Log)
		earsPaused := startVoice(ctx, j, sp, e.voiceLine, gw.paused.Load)
		go func() {
			err := StartEars(ctx, c, j.SessionID, opts, func(cmdID, text string, s coreapi.Status) {
				select {
				case local <- localStatus{cmdID, text, s}:
				case <-ctx.Done():
				}
			}, earsPaused)
			if err != nil && ctx.Err() == nil {
				earsErr <- fmt.Errorf("ears: %w", err)
				cancel()
			}
		}()
	}
	if !ears {
		startVoice(ctx, j, sp, e.voiceLine, gw.paused.Load)
	}
	viewDone := make(chan error, 1)
	go func() { viewDone <- gw.run(ctx) }()
	repDone := make(chan error, 1)
	go func() { repDone <- rep.wait(ctx) }()
	var err error
	select {
	case err = <-viewDone:
	case err = <-repDone:
		// The replicator stops after the last event of this participant. Let the view show it.
		if err == nil {
			select {
			case err = <-viewDone:
			case <-time.After(2 * time.Second):
			}
		}
	}
	cancel()
	rep.stop()
	select {
	case eerr := <-earsErr:
		return eerr
	default:
	}
	return err
}

func cmdLogPath(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, sid, pid, err := e.joined()
		if err != nil {
			return err
		}
		p, err := c.Config().Paths(sid, pid)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"sessionId": sid, "participantId": pid, "logPath": p.Log,
				"replicatorRunning": control.Running(p.Log)})
		} else {
			fmt.Fprintln(e.stdout, p.Log)
		}
		return nil
	}
}

// joined returns a client, the session and the participant.
func (e *env) joined() (coreapi.Client, string, string, error) {
	c, err := e.client()
	if err != nil {
		return nil, "", "", err
	}
	sid, err := e.sessionID(c)
	if err != nil {
		return nil, "", "", err
	}
	pid, err := c.ParticipantID(e.ctx)
	if err != nil {
		return nil, "", "", err
	}
	return c, sid, pid, nil
}

func cmdLeave(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, sid, pid, err := e.joined()
		if err != nil {
			return err
		}
		res, err := c.Leave(e.ctx, sid)
		if err != nil {
			return err
		}
		// The replicator stops after it wrote participant.left. Wait for it, so that a join right
		// after this starts a new one.
		if p, err := c.Config().Paths(sid, pid); err == nil {
			deadline := time.Now().Add(5 * time.Second)
			for control.Running(p.Log) && time.Now().Before(deadline) && e.ctx.Err() == nil {
				time.Sleep(20 * time.Millisecond)
			}
		}
		if e.json {
			out := coreapi.ResultJSON(res.GetResult())
			out["sessionEnded"] = res.GetSessionEnded()
			e.printJSON(out)
			return nil
		}
		if res.GetSessionEnded() {
			fmt.Fprintln(e.stderr, "You were the last human member in the session: the session has ended.")
		}
		return e.printResult(res.GetResult())
	}
}

// cmdModelsDownload downloads the models of the ears ahead of time, for example before the first
// meeting or while building an image. join --mic and --wav also do it when a model is missing.
func cmdModelsDownload(e *env, fs *flag.FlagSet) func([]string) error {
	var o ModelOptions
	modelFlags(fs, &o)
	return func(args []string) error {
		if len(args) > 1 {
			return usagef("usage: office models download [--language L] [--fast] [<name>]")
		}
		if len(args) == 1 {
			o.Name = args[0]
		}
		if DownloadModels == nil {
			return errEarsNotImplemented
		}
		return DownloadModels(e.ctx, o, e.progress)
	}
}

// cmdModelsList shows the model catalogue, what is downloaded, and which speech model join would
// use with the same options.
func cmdModelsList(e *env, fs *flag.FlagSet) func([]string) error {
	var o ModelOptions
	modelFlags(fs, &o)
	fs.StringVar(&o.Name, "model", "", "a name or a file, as for join (env OFFICE_WHISPER_MODEL)")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		if ListModels == nil {
			return errEarsNotImplemented
		}
		l, err := ListModels(o)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(l)
			return nil
		}
		for _, m := range l.Models {
			mark, have := " ", "not downloaded"
			if m.Selected {
				mark = "*"
			}
			if m.Downloaded {
				have = "downloaded"
			}
			langs := "all languages"
			if len(m.Languages) > 0 {
				langs = strings.Join(m.Languages, ", ")
			}
			fmt.Fprintf(e.stdout, "%s %-22s %5d MB  %-14s  %-14s  %s\n", mark, m.Name, (m.SizeBytes+500_000)/1_000_000, langs, have, m.About)
		}
		fmt.Fprintf(e.stdout, "selected for language %s: %s\n", l.Language, l.Selected)
		if l.Note != "" {
			fmt.Fprintln(e.stdout, l.Note)
		}
		return nil
	}
}

func modelFlags(fs *flag.FlagSet, o *ModelOptions) {
	fs.StringVar(&o.Language, "language", "", "spoken language, a code or a name (env OFFICE_WHISPER_LANGUAGE, default de)")
	fs.BoolVar(&o.Fast, "fast", false, "the fast model small instead of the best one for the language")
}

// followNames follows the local log and returns a function with the display names of the
// participants who joined the session so far, in the order they joined, each once.
func followNames(ctx context.Context, log string) func() []string {
	var mu sync.Mutex
	var names []string
	seen := map[string]bool{}
	go locallog.Follow(ctx, log, true, func(ev *sessionstreamv1.Event) error {
		if n := ev.GetParticipantJoined().GetDisplayName(); n != "" {
			mu.Lock()
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
			mu.Unlock()
		}
		return nil
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), names...)
	}
}
