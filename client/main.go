// Command office is the participant client (bb-participant-client): the office CLI, the log
// replicator ("office replicator run", started by "office meeting join"), the ears
// ("office meeting join --mic" or "--wav"), the voice ("office meeting join --speak"), the MCP server ("office mcp", client/mcp) and the
// agent runner ("office agent run", client/agentrunner). See
// client/cli, "office help" and docs/how-to/.
//
// The ears link whisper.cpp through cgo; build with "make build" (see README.md).
package main

import (
	"context"
	"io"
	"os"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	"github.com/mrsimpson/agentic-office/client/replicator"
	artifactsync "github.com/mrsimpson/agentic-office/client/sync"

	"github.com/mrsimpson/agentic-office/client/agentrunner"
	"github.com/mrsimpson/agentic-office/client/cli"
	"github.com/mrsimpson/agentic-office/client/core"
	"github.com/mrsimpson/agentic-office/client/ears"
	"github.com/mrsimpson/agentic-office/client/mcp"
	"github.com/mrsimpson/agentic-office/client/update"
	"github.com/mrsimpson/agentic-office/client/voice"
	voiceaudio "github.com/mrsimpson/agentic-office/client/voice/audio"
)

func main() {
	cli.Dial = core.Dial
	cli.DialGuest = core.DialGuest
	cli.NewReplicator = replicator.New
	cli.NewSync = artifactsync.New
	cli.NewUpdater = update.New
	cli.RunMCP = func(ctx context.Context, o cli.MCPOptions) error {
		s := &mcp.Server{Config: o.Config, Session: o.Session, Version: o.Version, Stderr: o.Stderr,
			Dial: core.Dial, NewReplicator: replicator.New, NewSync: artifactsync.New}
		return s.Run(ctx, io.NopCloser(o.Stdin), nopWriteCloser{o.Stdout})
	}
	cli.CheckAgent = func(ctx context.Context, sandbox string, h cli.AgentHarness) error {
		return agentrunner.CheckAgent(ctx, sandbox, runnerHarness(h))
	}
	cli.RunAgent = func(ctx context.Context, o cli.AgentOptions) error {
		return agentrunner.Run(ctx, agentrunner.Options{Config: o.Config, Session: o.Session, Task: o.Task, Role: o.Role,
			Harness: runnerHarness(o.Harness), Sandbox: o.Sandbox, SandboxAllow: o.SandboxAllow, SandboxRead: o.SandboxRead, SandboxHosts: o.SandboxHosts, Allow: o.Allow, AlsoAllow: o.AlsoAllow, Cwd: o.Cwd, Office: o.Office, Version: o.Version, Stderr: o.Stderr,
			TokenCheck: o.TokenCheck, MCP: runnerServers(o.MCP), Startup: o.Startup, StartupTimeout: o.StartupTimeout, Dial: core.Dial, NewReplicator: replicator.New,
			Wake: agentrunner.Wake{Strategy: o.Wake, Command: o.DecideCommand, URL: o.DecideURL, Model: o.DecideModel,
				APIKey: o.DecideKey, Threshold: o.DecideThreshold, Timeout: o.DecideTimeout}})
	}
	cli.CheckEars = func(ctx context.Context, o *cli.EarsOptions, progress func(string)) error {
		cfg := earsConfig(*o)
		return cfg.Prepare(ctx, progress)
	}
	cli.DownloadModels = func(ctx context.Context, o cli.ModelOptions, progress func(string)) error {
		return ears.DownloadModels(ctx, o.Name, o.Language, o.Fast, progress)
	}
	cli.ListModels = func(o cli.ModelOptions) (cli.ModelList, error) {
		ms, c, err := ears.Catalogue(o.Name, o.Language, o.Fast)
		if err != nil {
			return cli.ModelList{}, err
		}
		l := cli.ModelList{Selected: c.Name, Language: c.Language, Note: c.Note}
		if l.Selected == "" {
			l.Selected = c.Path
		}
		for _, m := range ms {
			l.Models = append(l.Models, cli.ModelEntry(m))
		}
		return l, nil
	}
	cli.StartEars = func(ctx context.Context, c coreapi.Speaker, sid string, o cli.EarsOptions,
		status func(cmdID, text string, s coreapi.Status), paused func() bool) error {
		e := &ears.Ears{Config: earsConfig(o), Client: c, SessionID: sid, Status: status, Paused: paused, Names: o.Names}
		if o.Report != nil || o.Signal != nil {
			e.Report = func(r ears.Report) {
				if o.Signal != nil && (r.Type == "no-signal" || r.Type == "signal") {
					o.Signal(r.Type == "signal", r.Source)
				}
				if o.Report != nil {
					o.Report(r.String(), r)
				}
			}
		}
		return e.Run(ctx)
	}
	cli.CheckVoice = func(name string, command []string) error {
		_, err := voiceaudio.FindEngine(name, command)
		return err
	}
	cli.StartVoice = func(ctx context.Context, o cli.VoiceOptions) error {
		eng, err := voiceaudio.FindEngine(o.Voice, o.Command)
		if err != nil {
			return err
		}
		// A command of the user may fail, for example with a voice that it does not know. The
		// speech program of the system, with its default voice, is the fallback.
		var fallback voiceaudio.Engine
		if len(o.Command) > 0 {
			fallback, _ = voiceaudio.FindEngine("", nil)
		}
		v := &voice.Voice{Config: voice.Config{Log: o.Log, Self: o.Self, JoinEventID: o.JoinEventID, Engine: eng,
			Fallback: fallback, Speaking: o.Speaking, Report: o.Report}}
		return v.Run(ctx)
	}
	cli.ExtractVocabulary = func(ctx context.Context, o cli.VocabularyOptions, progress func(string)) (cli.VocabularyResult, error) {
		x, err := ears.ExtractVocabulary(ctx, ears.ExtractOptions{Dir: o.Dir, Max: o.Max, NoModel: o.NoModel}, progress)
		if err != nil {
			return cli.VocabularyResult{}, err
		}
		if err := ears.WriteVocabulary(o.Out, o.Dir, x, o.Force); err != nil {
			return cli.VocabularyResult{}, err
		}
		r := cli.VocabularyResult{File: o.Out, Documents: x.Documents, Model: x.Model, Terms: []cli.VocabularyTerm{}}
		for _, t := range x.Terms {
			r.Terms = append(r.Terms, cli.VocabularyTerm(t))
		}
		return r, nil
	}
	cli.EnrolVoice = func(ctx context.Context, o cli.VoiceEnrolOptions, progress func(string)) (cli.VoicePrintResult, error) {
		r, err := ears.Enrol(ctx, ears.EnrolOptions{WAV: o.WAV, Out: o.Out, VADModel: o.VADModel, Seconds: o.Seconds, Replace: o.Replace}, progress)
		return cli.VoicePrintResult(r), err
	}
	cli.DebugVoice = func(ctx context.Context, o cli.VoiceDebugOptions, progress func(string)) ([]cli.VoiceDebugSentence, error) {
		list, err := ears.DebugVoice(ctx, ears.DebugVoiceOptions{WAV: o.WAV, VoicePrint: o.VoicePrint, VADModel: o.VADModel,
			MicDevice: o.MicDevice, Seconds: o.Seconds}, progress)
		out := make([]cli.VoiceDebugSentence, len(list))
		for i, d := range list {
			out[i] = cli.VoiceDebugSentence{AtMs: d.AtMs, AudioMs: d.AudioMs, SpeechMs: d.SpeechMs, Score: d.Score, KeptMs: d.KeptMs,
				DroppedMs: d.DroppedMs, Overlap: d.Overlap, Outcome: d.Outcome, Text: d.String()}
			for _, w := range d.Windows {
				out[i].Windows = append(out[i].Windows, cli.GateWindow(w))
			}
		}
		return out, err
	}
	cli.ShowVoicePrint = func(file string) (cli.VoicePrintInfo, error) {
		i, err := ears.ShowVoicePrint(file)
		return cli.VoicePrintInfo(i), err
	}
	cli.DeleteVoicePrint = ears.DeleteVoicePrint
	cli.Record = func(ctx context.Context, o cli.RecordOptions, progress func(string)) (*coreapi.Conversation, error) {
		cfg := earsConfig(o.Ears)
		if err := cfg.Prepare(ctx, progress); err != nil {
			return nil, err
		}
		return ears.Record(ctx, ears.RecordOptions{Config: cfg, Owner: o.Owner, Source: o.Source, Title: o.Title, Write: o.Write}, progress)
	}
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}

func earsConfig(o cli.EarsOptions) ears.Config {
	return ears.Config{Mic: o.Mic, MicDevice: o.MicDevice, WAV: o.WAV, Model: o.Model, Fast: o.Fast, VADModel: o.VADModel, Language: o.Language,
		Threads: o.Threads, EndSilence: o.EndSilence, TurnSilence: o.TurnSilence, Vocabulary: o.Vocabulary, Context: o.Context,
		VoicePrint: o.VoicePrint, NoVoicePrint: o.NoVoicePrint, Debug: o.Debug}
}

// runnerServers hands the extra MCP servers of the configuration to the runner.
func runnerServers(in []cli.MCPServer) []agentrunner.MCPServer {
	out := make([]agentrunner.MCPServer, len(in))
	for i, s := range in {
		out[i] = agentrunner.MCPServer(s)
	}
	return out
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// runnerHarness hands the harness of the CLI to the runner.
func runnerHarness(h cli.AgentHarness) agentrunner.Harness {
	return agentrunner.Harness{Kind: h.Kind, Command: h.Command, Version: h.Version, Unset: h.Unset, Config: h.Config}
}
