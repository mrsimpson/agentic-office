package mcp

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mrsimpson/agentic-office/client/mcp/tools"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	"github.com/mrsimpson/agentic-office/client/replicator/control"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	slidesv1 "github.com/mrsimpson/agentic-office/hub/slides/api"
)

// Tool names use "_" where the architecture writes "." (meeting.join is meeting_join): many MCP
// clients and model APIs accept only letters, digits, "_" and "-" in tool names.

// tool adds a tool whose handler gets a client. The handler returns the output object, or an
// error that becomes {"error":{"code","message"}} with IsError set.
func tool[In any](srv *sdk.Server, s *Server, t *sdk.Tool, f func(ctx context.Context, c coreapi.Client, in In) (any, error)) {
	sdk.AddTool(srv, t, func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, any, error) {
		c, err := s.dial()
		if err == nil {
			var v any
			if v, err = f(ctx, c, in); err == nil {
				return okResult(v), nil, nil
			}
		}
		return errorResult(errorCode(err), err.Error(), coreapi.ErrorDetailJSON(err)), nil, nil
	})
}

// sessionTool adds a session command: it resolves the session and returns {"event", "duplicate"}.
func sessionTool[In any](srv *sdk.Server, s *Server, t *sdk.Tool, session func(In) string,
	f func(ctx context.Context, c coreapi.Client, sid string, in In) (*sessioncommandsv1.CommandResult, error)) {
	tool(srv, s, t, func(ctx context.Context, c coreapi.Client, in In) (any, error) {
		sid, err := s.sessionID(ctx, c, session(in))
		if err != nil {
			return nil, err
		}
		res, err := f(ctx, c, sid, in)
		if err != nil {
			return nil, err
		}
		return coreapi.ResultJSON(res), nil
	})
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func (s *Server) addTools(srv *sdk.Server) {
	tool(srv, s, tools.MeetingJoin,
		func(ctx context.Context, c coreapi.Client, in tools.JoinIn) (any, error) {
			if blank(in.Session) {
				return nil, usagef("session is required")
			}
			j, err := c.Join(ctx, in.Session, coreapi.JoinOptions{DisplayName: in.Name})
			if err != nil {
				return nil, err
			}
			pid, err := s.startReplicator(c, j)
			if err != nil {
				return nil, err
			}
			s.followClone(c)
			return map[string]any{"sessionId": j.SessionID, "participantId": j.ParticipantID, "logPath": j.Paths.Log,
				"replicatorPid": pid, "event": coreapi.EventJSON(j.Result.GetEvent()), "duplicate": j.Result.GetDuplicate()}, nil
		})

	tool(srv, s, tools.MeetingLog,
		func(ctx context.Context, c coreapi.Client, in tools.SessionIn) (any, error) {
			sid, err := s.sessionID(ctx, c, in.Session)
			if err != nil {
				return nil, err
			}
			pid, err := c.ParticipantID(ctx)
			if err != nil {
				return nil, err
			}
			p, err := c.Config().Paths(sid, pid)
			if err != nil {
				return nil, err
			}
			return map[string]any{"sessionId": sid, "participantId": pid, "logPath": p.Log,
				"replicatorRunning": control.Running(p.Log)}, nil
		})

	sessionTool(srv, s, tools.MeetingLeave,
		func(in tools.SessionIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, _ tools.SessionIn) (*sessioncommandsv1.CommandResult, error) {
			left, err := c.Leave(ctx, sid)
			if err != nil {
				return nil, err
			}
			res := left.GetResult()
			// The replicator stops after it wrote participant.left. Wait for it, so that a join
			// right after this starts a new one.
			if pid, err := c.ParticipantID(ctx); err == nil {
				if p, err := c.Config().Paths(sid, pid); err == nil {
					deadline := time.Now().Add(5 * time.Second)
					for control.Running(p.Log) && time.Now().Before(deadline) && ctx.Err() == nil {
						time.Sleep(20 * time.Millisecond)
					}
				}
			}
			return res, nil
		})

	simple := func(t *sdk.Tool, f func(coreapi.Client, context.Context, string) (*sessioncommandsv1.CommandResult, error)) {
		sessionTool(srv, s, t,
			func(in tools.SessionIn) string { return in.Session },
			func(ctx context.Context, c coreapi.Client, sid string, _ tools.SessionIn) (*sessioncommandsv1.CommandResult, error) {
				return f(c, ctx, sid)
			})
	}
	simple(tools.MeetingPause, coreapi.Client.Pause)
	simple(tools.MeetingResume, coreapi.Client.Resume)

	tool(srv, s, tools.MeetingEnd,
		func(ctx context.Context, c coreapi.Client, in tools.EndIn) (any, error) {
			sid, err := s.sessionID(ctx, c, in.Session)
			if err != nil {
				return nil, err
			}
			end, err := c.EndSession(ctx, sid)
			if err != nil {
				return nil, err
			}
			out := coreapi.EndJSON(end)
			if in.Release {
				rel, err := c.ReleaseSession(ctx, sid, "")
				if err != nil {
					return nil, fmt.Errorf("the session has ended, but the release failed: %w", err)
				}
				out["released"] = coreapi.ReleaseJSON(rel)
			}
			return out, nil
		})

	tool(srv, s, tools.SessionRelease,
		func(ctx context.Context, c coreapi.Client, in tools.ReleaseIn) (any, error) {
			sid, err := s.sessionID(ctx, c, in.Session)
			if err != nil {
				return nil, err
			}
			rel, err := c.ReleaseSession(ctx, sid, in.AcceptQuotes)
			if err != nil {
				return nil, err
			}
			return coreapi.ReleaseJSON(rel), nil
		})

	simple(tools.SessionHold, coreapi.Client.ObjectToRelease)

	sessionTool(srv, s, tools.UtteranceSay,
		func(in tools.SayIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, in tools.SayIn) (*sessioncommandsv1.CommandResult, error) {
			if blank(in.Text) {
				return nil, usagef("text is required")
			}
			return c.Say(ctx, sid, in.Text)
		})

	sessionTool(srv, s, tools.UtteranceOffTheRecord,
		func(in tools.OffTheRecordIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, in tools.OffTheRecordIn) (*sessioncommandsv1.CommandResult, error) {
			switch {
			case in.Last && in.EventID != 0, !in.Last && in.EventID == 0:
				return nil, usagef("give eventId or last=true, not both and not neither")
			case in.Last:
				return c.MarkOffTheRecordLast(ctx, sid)
			}
			return c.MarkOffTheRecord(ctx, sid, in.EventID)
		})

	sessionTool(srv, s, tools.UtteranceCorrect,
		func(in tools.CorrectIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, in tools.CorrectIn) (*sessioncommandsv1.CommandResult, error) {
			if in.EventID == 0 {
				return nil, usagef("eventId is required")
			}
			if blank(in.Text) {
				return nil, usagef("text is required")
			}
			return c.CorrectUtterance(ctx, sid, in.EventID, strings.TrimSpace(in.Text))
		})

	sessionTool(srv, s, tools.SignalTurnEnd,
		func(in tools.TurnEndIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, in tools.TurnEndIn) (*sessioncommandsv1.CommandResult, error) {
			return c.TurnEnd(ctx, sid, in.Participant)
		})

	sessionTool(srv, s, tools.SignalSilenceLong,
		func(in tools.SilenceIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, in tools.SilenceIn) (*sessioncommandsv1.CommandResult, error) {
			d, err := time.ParseDuration(in.Duration)
			if err != nil || d <= 0 {
				return nil, usagef("duration must be a positive duration such as \"12s\", not %q", in.Duration)
			}
			return c.SilenceLong(ctx, sid, d)
		})

	sessionTool(srv, s, tools.SignalAddressed,
		func(in tools.AddressedIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, in tools.AddressedIn) (*sessioncommandsv1.CommandResult, error) {
			if blank(in.Participant) || in.UtteranceEventID == 0 {
				return nil, usagef("participant and utteranceEventId are required")
			}
			return c.Addressed(ctx, sid, in.Participant, in.UtteranceEventID)
		})

	sessionTool(srv, s, tools.HandRaise,
		func(in tools.HandIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, in tools.HandIn) (*sessioncommandsv1.CommandResult, error) {
			return c.RaiseHand(ctx, sid, in.Topic)
		})

	sessionTool(srv, s, tools.MinutesUpdate,
		func(in tools.MinutesIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, in tools.MinutesIn) (*sessioncommandsv1.CommandResult, error) {
			text := in.Text
			switch {
			case in.File != "" && in.Text != "":
				return nil, usagef("give text or file, not both")
			case in.File != "":
				b, err := os.ReadFile(in.File)
				if err != nil {
					return nil, err
				}
				text = string(b)
			}
			if blank(text) {
				return nil, usagef("text or file is required")
			}
			return c.UpdateMinutes(ctx, sid, text)
		})

	sessionTool(srv, s, tools.StageFocus,
		func(in tools.StageFocusIn) string { return in.Session },
		func(ctx context.Context, c coreapi.Client, sid string, in tools.StageFocusIn) (*sessioncommandsv1.CommandResult, error) {
			if blank(in.ArtifactID) {
				return nil, usagef("artifactId is required")
			}
			return c.FocusArtifact(ctx, sid, in.ArtifactID)
		})

	tool(srv, s, tools.StageLink,
		func(ctx context.Context, c coreapi.Client, in tools.SessionIn) (any, error) {
			sid, err := s.sessionID(ctx, c, in.Session)
			if err != nil {
				return nil, err
			}
			// The tool gives the read-only link: it is for people without a client.
			res, err := c.StageLink(ctx, sid, true)
			if err != nil {
				return nil, err
			}
			return map[string]any{"url": res.GetUrl(), "expiresAt": res.GetExpiresAt().AsTime().Format(time.RFC3339)}, nil
		})

	// deckText reads the deck of slides_create and slides_change: the content or a local file.
	deckText := func(in tools.SlidesIn) (string, error) {
		if blank(in.Path) {
			return "", usagef("path is required")
		}
		if (in.Content != "") == (in.File != "") {
			return "", usagef("give exactly one of content or file")
		}
		if in.File != "" {
			b, err := os.ReadFile(in.File)
			if err != nil {
				return "", err
			}
			return string(b), nil
		}
		return in.Content, nil
	}
	deckResult := func(d *slidesv1.DeckVersion, dup bool) any {
		return map[string]any{"path": d.GetPath(), "version": d.GetVersion(), "staged": d.GetStaged(), "duplicate": dup}
	}
	tool(srv, s, tools.SlidesCreate,
		func(ctx context.Context, c coreapi.Client, in tools.SlidesIn) (any, error) {
			text, err := deckText(in)
			if err != nil {
				return nil, err
			}
			res, err := c.CreateDeck(ctx, in.Path, text, in.Session)
			if err != nil {
				return nil, err
			}
			return deckResult(res.GetDeck(), res.GetDuplicate()), nil
		})
	tool(srv, s, tools.SlidesChange,
		func(ctx context.Context, c coreapi.Client, in tools.SlidesIn) (any, error) {
			if blank(in.BaseVersion) {
				return nil, usagef("baseVersion is required")
			}
			text, err := deckText(in)
			if err != nil {
				return nil, err
			}
			res, err := c.ChangeDeck(ctx, in.Path, text, in.BaseVersion, in.Session)
			if err != nil {
				return nil, err
			}
			return deckResult(res.GetDeck(), res.GetDuplicate()), nil
		})
	tool(srv, s, tools.SlidesRemove,
		func(ctx context.Context, c coreapi.Client, in tools.DeckRemoveIn) (any, error) {
			if blank(in.Path) || blank(in.BaseVersion) || blank(in.Session) {
				return nil, usagef("path, baseVersion and session are required")
			}
			res, err := c.RemoveDeck(ctx, in.Path, in.BaseVersion, in.Session)
			if err != nil {
				return nil, err
			}
			return map[string]any{"path": in.Path, "duplicate": res.GetDuplicate()}, nil
		})

	documentResult := func(path, version string, staged, dup bool, hints []string) any {
		if hints == nil {
			hints = []string{}
		}
		return map[string]any{"path": path, "version": version, "staged": staged, "duplicate": dup, "hints": hints}
	}
	tool(srv, s, tools.DocumentCreate,
		func(ctx context.Context, c coreapi.Client, in tools.DocumentIn) (any, error) {
			if blank(in.Path) || blank(in.Content) {
				return nil, usagef("path and content are required")
			}
			res, err := c.CreateDocument(ctx, in.Path, in.Content, in.Session)
			if err != nil {
				return nil, err
			}
			return documentResult(res.GetDocument().GetPath(), res.GetDocument().GetVersion(), res.GetDocument().GetStaged(), res.GetDuplicate(), res.GetHints()), nil
		})
	tool(srv, s, tools.DocumentChange,
		func(ctx context.Context, c coreapi.Client, in tools.DocumentIn) (any, error) {
			if blank(in.Path) || blank(in.Content) || blank(in.BaseVersion) {
				return nil, usagef("path, content and baseVersion are required")
			}
			res, err := c.ChangeDocument(ctx, in.Path, in.Content, in.BaseVersion, in.Session)
			if err != nil {
				return nil, err
			}
			return documentResult(res.GetDocument().GetPath(), res.GetDocument().GetVersion(), res.GetDocument().GetStaged(), res.GetDuplicate(), res.GetHints()), nil
		})
	tool(srv, s, tools.DocumentRemove,
		func(ctx context.Context, c coreapi.Client, in tools.DocumentRemoveIn) (any, error) {
			if blank(in.Path) || blank(in.BaseVersion) || blank(in.Session) {
				return nil, usagef("path, baseVersion and session are required")
			}
			res, err := c.RemoveDocument(ctx, in.Path, in.BaseVersion, in.Session)
			if err != nil {
				return nil, err
			}
			return map[string]any{"path": in.Path, "duplicate": res.GetDuplicate()}, nil
		})
	tool(srv, s, tools.DocumentGet,
		func(ctx context.Context, c coreapi.Client, in tools.FileIn) (any, error) {
			if blank(in.Path) {
				return nil, usagef("path is required")
			}
			f, err := c.ReadFile(ctx, in.Path)
			if err != nil {
				return nil, err
			}
			return map[string]any{"path": f.GetPath(), "version": f.GetVersion(), "staged": f.GetStaged(), "content": string(f.GetContent())}, nil
		})
	tool(srv, s, tools.DocumentList,
		func(ctx context.Context, c coreapi.Client, in tools.FileIn) (any, error) {
			dir := in.Path
			if blank(dir) {
				dir = "documents"
			}
			files, err := c.ListFiles(ctx, dir)
			if err != nil {
				return nil, err
			}
			list := make([]map[string]any, 0, len(files))
			for _, f := range files {
				list = append(list, map[string]any{"path": f.GetPath(), "version": f.GetVersion(), "staged": f.GetStaged()})
			}
			return map[string]any{"files": list}, nil
		})

	tool(srv, s, tools.DecisionRecord,
		func(ctx context.Context, c coreapi.Client, in tools.DecisionRecordIn) (any, error) {
			if blank(in.Text) {
				return nil, usagef("text is required")
			}
			res, err := c.RecordDecision(ctx, in.Text, in.Session, coreapi.DecisionSections{
				Title: in.Title, Context: in.Context, Consequences: in.Consequences, Supersedes: in.Supersedes})
			if err != nil {
				return nil, err
			}
			return map[string]any{"decision": coreapi.MessageJSON(res.GetDecision()), "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.DecisionList,
		func(ctx context.Context, c coreapi.Client, in tools.ListIn) (any, error) {
			ds, err := c.ListDecisions(ctx, in.AfterID, in.Session, in.Limit)
			if err != nil {
				return nil, err
			}
			out := make([]any, len(ds))
			for i, d := range ds {
				out[i] = coreapi.MessageJSON(d)
			}
			return map[string]any{"decisions": out}, nil
		})

	tool(srv, s, tools.NoteAdd,
		func(ctx context.Context, c coreapi.Client, in tools.NoteIn) (any, error) {
			if blank(in.Text) {
				return nil, usagef("text is required")
			}
			original, err := originalTime(in.OriginalTime)
			if err != nil {
				return nil, err
			}
			res, err := c.AddNote(ctx, in.Text, in.Session, in.Tags, original)
			if err != nil {
				return nil, err
			}
			return map[string]any{"note": coreapi.MessageJSON(res.GetNote()), "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.NoteList,
		func(ctx context.Context, c coreapi.Client, in tools.ListIn) (any, error) {
			ns, err := c.ListNotes(ctx, in.AfterID, in.Session, in.Limit)
			if err != nil {
				return nil, err
			}
			out := make([]any, len(ns))
			for i, n := range ns {
				out[i] = coreapi.MessageJSON(n)
			}
			return map[string]any{"notes": out}, nil
		})

	tool(srv, s, tools.IngestSet,
		func(ctx context.Context, c coreapi.Client, in tools.IngestIn) (any, error) {
			if (in.Session == "") == (in.Source == "") {
				return nil, usagef("name either session or source")
			}
			if (in.Until == "") == !in.Clear {
				return nil, usagef("give either until or clear")
			}
			var until time.Time
			if in.Until != "" {
				t, err := time.Parse(time.RFC3339Nano, in.Until)
				if err != nil {
					return nil, usagef("until %q is not a time in RFC 3339, for example 2026-12-08T09:00:00Z", in.Until)
				}
				until = t
			}
			res, err := c.SetIngestedDate(ctx, in.Session, in.Source, until)
			if err != nil {
				return nil, err
			}
			return map[string]any{"state": coreapi.MessageJSON(res.GetState()), "unchanged": res.GetUnchanged()}, nil
		})

	tool(srv, s, tools.IngestShow,
		func(ctx context.Context, c coreapi.Client, in tools.IngestIn) (any, error) {
			if (in.Session == "") == (in.Source == "") {
				return nil, usagef("name either session or source")
			}
			st, err := c.GetIngestState(ctx, in.Session, in.Source)
			if err != nil {
				return nil, err
			}
			return map[string]any{"state": coreapi.MessageJSON(st)}, nil
		})

	tool(srv, s, tools.DecisionChange,
		func(ctx context.Context, c coreapi.Client, in tools.DecisionChangeIn) (any, error) {
			if in.ID == 0 || blank(in.Text) || blank(in.Session) {
				return nil, usagef("id, text and session are required")
			}
			res, err := c.ChangeDecision(ctx, in.ID, in.Session, in.Text, coreapi.DecisionSections{
				Title: in.Title, Context: in.Context, Consequences: in.Consequences, Supersedes: in.Supersedes})
			if err != nil {
				return nil, err
			}
			return map[string]any{"decision": coreapi.MessageJSON(res.GetDecision()), "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.DecisionRemove,
		func(ctx context.Context, c coreapi.Client, in tools.RemoveIn) (any, error) {
			if in.ID == 0 || blank(in.Session) {
				return nil, usagef("id and session are required")
			}
			res, err := c.RemoveDecision(ctx, in.ID, in.Session)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": in.ID, "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.NoteChange,
		func(ctx context.Context, c coreapi.Client, in tools.ChangeIn) (any, error) {
			if in.ID == 0 || blank(in.Text) || blank(in.Session) {
				return nil, usagef("id, text and session are required")
			}
			original, err := originalTime(in.OriginalTime)
			if err != nil {
				return nil, err
			}
			res, err := c.ChangeNote(ctx, in.ID, in.Session, in.Text, in.Tags, original)
			if err != nil {
				return nil, err
			}
			return map[string]any{"note": coreapi.MessageJSON(res.GetNote()), "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.NoteRemove,
		func(ctx context.Context, c coreapi.Client, in tools.RemoveIn) (any, error) {
			if in.ID == 0 || blank(in.Session) {
				return nil, usagef("id and session are required")
			}
			res, err := c.RemoveNote(ctx, in.ID, in.Session)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": in.ID, "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.MinutesChange,
		func(ctx context.Context, c coreapi.Client, in tools.ChangeIn) (any, error) {
			if in.ID == 0 || blank(in.Text) || blank(in.Session) {
				return nil, usagef("id, text and session are required")
			}
			res, err := c.ChangeMinutes(ctx, in.ID, in.Session, in.Text)
			if err != nil {
				return nil, err
			}
			return map[string]any{"minutes": coreapi.MessageJSON(res.GetMinutes()), "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.MinutesRemove,
		func(ctx context.Context, c coreapi.Client, in tools.RemoveIn) (any, error) {
			if in.ID == 0 || blank(in.Session) {
				return nil, usagef("id and session are required")
			}
			res, err := c.RemoveMinutes(ctx, in.ID, in.Session)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": in.ID, "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.MinutesGet,
		func(ctx context.Context, c coreapi.Client, in tools.MinutesGetIn) (any, error) {
			sid, err := s.sessionID(ctx, c, in.Session)
			if err != nil {
				return nil, err
			}
			m, err := c.GetMinutes(ctx, sid)
			if err != nil {
				return nil, err
			}
			return map[string]any{"minutes": coreapi.MessageJSON(m)}, nil
		})

	tool(srv, s, tools.MinutesList,
		func(ctx context.Context, c coreapi.Client, in tools.ListIn) (any, error) {
			ms, err := c.ListMinutes(ctx, in.AfterID, in.Session, in.Limit)
			if err != nil {
				return nil, err
			}
			out := make([]any, len(ms))
			for i, m := range ms {
				out[i] = coreapi.MessageJSON(m)
			}
			return map[string]any{"minutes": out}, nil
		})

	tool(srv, s, tools.TaskCreate,
		func(ctx context.Context, c coreapi.Client, in tools.TaskCreateIn) (any, error) {
			if blank(in.Title) {
				return nil, usagef("title is required")
			}
			res, err := c.CreateTask(ctx, coreapi.TaskDraft{Title: in.Title, Description: in.Description, Assignee: in.Assignee,
				Status: in.Status, SessionID: in.Session})
			if err != nil {
				return nil, err
			}
			return map[string]any{"task": coreapi.MessageJSON(res.GetTask()), "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.TaskGet,
		func(ctx context.Context, c coreapi.Client, in tools.TaskRefIn) (any, error) {
			if blank(in.Ref) {
				return nil, usagef("ref is required")
			}
			t, err := c.GetTask(ctx, in.Ref)
			if err != nil {
				return nil, err
			}
			return map[string]any{"task": coreapi.MessageJSON(t)}, nil
		})

	tool(srv, s, tools.TaskList,
		func(ctx context.Context, c coreapi.Client, in tools.TaskListIn) (any, error) {
			ts, next, err := c.ListTasks(ctx, coreapi.TaskFilter{Statuses: in.Statuses, Assignee: in.Assignee, SessionID: in.Session,
				PageToken: in.PageToken, Limit: in.Limit})
			if err != nil {
				return nil, err
			}
			out := make([]any, len(ts))
			for i, t := range ts {
				out[i] = coreapi.MessageJSON(t)
			}
			return map[string]any{"tasks": out, "nextPageToken": next}, nil
		})

	tool(srv, s, tools.TaskUpdate,
		func(ctx context.Context, c coreapi.Client, in tools.TaskUpdateIn) (any, error) {
			if blank(in.Ref) {
				return nil, usagef("ref is required")
			}
			res, err := c.UpdateTask(ctx, in.Ref, coreapi.TaskChange{Title: in.Title, Description: in.Description,
				Assignee: in.Assignee, Status: in.Status, SessionID: in.Session})
			if err != nil {
				return nil, err
			}
			return map[string]any{"task": coreapi.MessageJSON(res.GetTask()), "duplicate": res.GetDuplicate()}, nil
		})

	tool(srv, s, tools.SessionImport,
		func(ctx context.Context, c coreapi.Client, in tools.ImportIn) (any, error) {
			conv := in.Conversation
			switch {
			case (in.File == "") == (conv == nil):
				return nil, usagef("give exactly one of file or conversation")
			case in.File != "":
				f, err := os.Open(in.File)
				if err != nil {
					return nil, err
				}
				defer f.Close()
				if conv, err = coreapi.ParseConversation(f); err != nil {
					return nil, err
				}
			}
			im, err := c.Import(ctx, in.Session, conv)
			if err != nil {
				return nil, err
			}
			return coreapi.ImportedJSON(im), nil
		})

	tool(srv, s, tools.MeetingEvents,
		func(ctx context.Context, c coreapi.Client, in tools.EventsIn) (any, error) {
			sid, err := s.sessionID(ctx, c, in.Session)
			if err != nil {
				return nil, err
			}
			evs, more, err := c.Events(ctx, sid, in.After, in.Limit)
			if err != nil {
				return nil, err
			}
			out := make([]any, len(evs))
			for i, ev := range evs {
				out[i] = coreapi.EventJSON(ev)
			}
			return map[string]any{"events": out, "more": more}, nil
		})

	tool(srv, s, tools.Whoami,
		func(ctx context.Context, c coreapi.Client, _ tools.NoIn) (any, error) {
			pid, err := c.ParticipantID(ctx)
			if err != nil {
				return nil, err
			}
			return map[string]any{"participantId": pid, "keyId": c.KeyID()}, nil
		})
}

// originalTime reads the input originalTime of note_add and note_change. Empty is the zero time.
func originalTime(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return time.Time{}, usagef("originalTime %q is not a time in RFC 3339, for example 2026-03-02T09:00:00Z", v)
	}
	return t, nil
}
