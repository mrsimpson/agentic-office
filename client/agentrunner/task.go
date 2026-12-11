package agentrunner

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mrsimpson/agentic-office/client/agentrunner/acpclient"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"

	acp "github.com/coder/acp-go-sdk"
)

// envSession is the environment variable that names the default session of the MCP server. The
// MCP server of a task run must not inherit it: the run has no session.
const envSession = "OFFICE_SESSION"

// runTask runs one task without a session (dec-agent-task-mode): it starts the harness, opens one
// ACP session with the office MCP server started without a session, sends one prompt with the role
// and the task, waits for the end of the turn and stops the harness. It joins no session, runs no
// replicator, follows no log, uses no wake strategy and never restarts the harness. A turn that
// does not end well, or a harness that stops, is an error.
func runTask(ctx context.Context, o Options) error {
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	logf := log.New(o.Stderr, "office agent: ", log.LstdFlags).Printf
	cfg, err := absConfig(o.Config)
	if err != nil {
		return err
	}
	o.Config = cfg
	if o.Cwd == "" {
		if o.Cwd, err = os.Getwd(); err != nil {
			return err
		}
	}
	if o.Cwd, err = filepath.Abs(o.Cwd); err != nil {
		return err
	}
	if o.Office == "" {
		if o.Office, err = lookupOffice(); err != nil {
			return err
		}
	}
	extra, err := mcpServers(o.MCP)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	c, err := o.Dial(cfg)
	if err != nil {
		return err
	}
	// The first call authenticates, so that a wrong key or a removed team agent fails here and not
	// in the middle of the task.
	self, err := c.ParticipantID(ctx)
	if err != nil {
		return fmt.Errorf("authenticate: %w", err)
	}
	logf("running one task as %s; no session", self)

	injectSkills(o.Cwd, logf)
	runStartup(ctx, o, logf)
	officeEnv := []acp.EnvVariable{absEnv(coreapi.EnvHub, cfg.Hub), absEnv(coreapi.EnvCACert, cfg.CACert),
		absEnv(coreapi.EnvRuntimeDir, cfg.RuntimeDir), absEnv(coreapi.EnvTenant, cfg.Tenant),
		absEnv(coreapi.EnvNoConfigFiles, "1"), absEnv(envSession, "")}
	if cfg.TeamAgent != "" {
		tokenFile, err := keepTokenFile(ctx, cancel, c, cfg, "task-"+strconv.Itoa(os.Getpid()), o.TokenCheck, logf)
		if err != nil {
			return err
		}
		// The renewal goroutine removes the file too, but the run may end before it does.
		defer func() { _ = os.Remove(tokenFile) }()
		officeEnv = append(officeEnv, absEnv(coreapi.EnvTokenFile, tokenFile))
	} else {
		officeEnv = append(officeEnv, absEnv(coreapi.EnvKey, cfg.KeyFile))
	}
	office := acp.McpServerStdio{Name: "office", Command: o.Office, Args: []string{"mcp"}, Env: officeEnv}

	command, err := o.harnessCommand(ctx, logf)
	if err != nil {
		return err
	}
	h, err := acpclient.Start(command, o.Stderr, logf, acpclient.Rule{Globs: o.Allow, Also: o.AlsoAllow, Read: []string{filepath.Join(o.Cwd, skillsDir)}, Cwd: o.Cwd})
	if err != nil {
		return err
	}
	defer func() {
		h.Stop()
		logf("harness stopped")
	}()
	if err := h.Open(ctx, o.Cwd, append([]acp.McpServer{{Stdio: &office}}, extra...), o.Version); err != nil {
		return o.withSandboxHint(h, err)
	}
	logf("sending the task")
	t, err := h.Prompt(ctx, taskPrompt(o.Role, o.Task))
	// The end of ctx for a reason (a team agent that ended) is the error of the run.
	if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
		return cause
	}
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("the task was interrupted before the turn ended: %w", ctx.Err())
		}
		return fmt.Errorf("prompt: %w", err)
	}
	if t.Reply != "" {
		logf("the reply of the agent: %s", oneLine(t.Reply, maxQuote))
	}
	if t.Stop != acp.StopReasonEndTurn {
		return fmt.Errorf("the turn did not end well: stop reason %q", t.Stop)
	}
	logf("the agent ended its turn (%s)", t.Stop)
	return nil
}

// taskPrompt is the one prompt of a task run: the role and the task, and no instructions for a
// meeting.
func taskPrompt(role, task string) string {
	var b strings.Builder
	b.WriteString("You work as an agent of the agentic office. You run once, without a meeting: nobody else takes part, and no session is open. The tools of the MCP server \"office\" act as you. Tools that need a session take it as an argument.\n\n")
	b.WriteString("Your role:\n")
	if role = strings.TrimSpace(role); role != "" {
		b.WriteString(role)
	} else {
		b.WriteString("No role was given. Do the task below.")
	}
	b.WriteString("\n\nYour task:\n")
	b.WriteString(strings.TrimSpace(task))
	b.WriteString("\n\nDo the task, then end your turn. I stop after your turn. Nobody can answer questions, so decide yourself and say in your last message what you did and what you could not do.")
	return b.String()
}
