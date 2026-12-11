// Package acpclient is the client side of the Agent Client Protocol (if-acp-client): the agent
// runner is the ACP client of an agent harness, for example Claude Code through its ACP adapter,
// opencode or Kiro (dec-agent-runner-acp).
//
// It starts the harness command in its own process group and talks JSON-RPC with it over its
// standard input and output (github.com/coder/acp-go-sdk, protocol version 1). It offers no file
// system and no terminal. It opens one ACP session with the MCP servers it is given, sends prompts
// and waits for the end of each turn. It reports the reply text and the tool calls of each turn.
// It answers the permission requests of the harness by a Rule: by default the office tools only,
// and never a tool of kind execute, edit, delete or move; with patterns of the user, exactly the
// tools whose title matches. A call of kind read whose paths all lie in a folder of Rule.Read is
// allowed too. The title, kind and paths come from the request, else from the session/update of
// the same tool call. Stop closes the harness's stdin,
// then sends SIGTERM and at last SIGKILL to its process group.
package acpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

// Harness is a running agent harness and the ACP connection to it. The runner is the ACP client.
type Harness struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	conn  *acp.ClientSideConnection
	cl    *acpClient
	done  chan struct{} // closed when the process has exited
	err   error         // exit error, valid after done
	sid   acp.SessionId
	logf  func(string, ...any)
}

// Start starts the harness command with its own process group, so that stopping it also
// stops its children (for example node under npx). Its stderr goes to stderr.
func Start(command []string, stderr io.Writer, logf func(string, ...any), allow Rule) (*Harness, error) {
	if len(command) == 0 {
		return nil, errors.New("no harness command")
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start the harness %q: %w", command[0], err)
	}
	h := &Harness{cmd: cmd, stdin: in, done: make(chan struct{}), logf: logf}
	h.cl = &acpClient{logf: logf, allow: allow, tools: map[acp.ToolCallId]toolInfo{}}
	h.conn = acp.NewClientSideConnection(h.cl, in, out)
	go func() {
		h.err = cmd.Wait()
		close(h.done)
	}()
	return h, nil
}

// OnToolCall sets a function that learns of every new tool call of the agent, with its title and
// kind. Set it before the first prompt. It must not block.
func (h *Harness) OnToolCall(f func(title string, kind acp.ToolKind)) {
	h.cl.mu.Lock()
	h.cl.onTool = f
	h.cl.mu.Unlock()
}

// Open negotiates the protocol and opens one ACP session with the given MCP servers. A server
// that needs a transport which the harness does not offer (HTTP or SSE, by the capabilities that
// it announces) is left out with a warning in the log, and the session opens without it.
func (h *Harness) Open(ctx context.Context, cwd string, servers []acp.McpServer, version string) error {
	ini, err := h.call(ctx, func(ctx context.Context) (any, error) {
		return h.conn.Initialize(ctx, acp.InitializeRequest{
			ProtocolVersion:    acp.ProtocolVersionNumber,
			ClientCapabilities: acp.ClientCapabilities{}, // no file system, no terminal
			ClientInfo:         &acp.Implementation{Name: "agentic-office", Version: version},
		})
	})
	if err != nil {
		return fmt.Errorf("ACP initialize: %w", err)
	}
	ir := ini.(acp.InitializeResponse)
	if ir.ProtocolVersion != acp.ProtocolVersionNumber {
		return fmt.Errorf("the harness speaks ACP version %d; the runner speaks %d", ir.ProtocolVersion, acp.ProtocolVersionNumber)
	}
	name := "harness"
	if ir.AgentInfo != nil {
		name = ir.AgentInfo.Name + " " + ir.AgentInfo.Version
	}
	h.logf("ACP harness %s, protocol version %d", name, ir.ProtocolVersion)
	servers = h.usable(servers, ir.AgentCapabilities.McpCapabilities)
	ns, err := h.call(ctx, func(ctx context.Context) (any, error) {
		return h.conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: servers})
	})
	if err != nil {
		if len(ir.AuthMethods) > 0 {
			return fmt.Errorf("ACP session/new: %w (the harness may need a login first; log in with the harness itself)", err)
		}
		return fmt.Errorf("ACP session/new: %w", err)
	}
	h.sid = ns.(acp.NewSessionResponse).SessionId
	h.logf("ACP session %s", h.sid)
	return nil
}

// usable returns the servers that the harness can use, by its MCP capabilities.
func (h *Harness) usable(servers []acp.McpServer, c acp.McpCapabilities) []acp.McpServer {
	out := make([]acp.McpServer, 0, len(servers))
	for _, s := range servers {
		switch {
		case s.Http != nil && !c.Http:
			h.logf("WARNING: the harness does not support MCP servers over HTTP; leaving out %q", s.Http.Name)
		case s.Sse != nil && !c.Sse:
			h.logf("WARNING: the harness does not support MCP servers over SSE; leaving out %q", s.Sse.Name)
		default:
			out = append(out, s)
		}
	}
	return out
}

// Turn is the end of one turn of the agent.
type Turn struct {
	// Stop is the stop reason of the harness.
	Stop acp.StopReason
	// Reply is the text that the agent wrote in its chat during the turn. It reaches nobody but
	// the runner.
	Reply string
	// Tools are the titles of the tool calls of the turn, in order.
	Tools []string
}

// Prompt sends one prompt and waits for the end of the agent's turn. It returns the stop reason,
// the reply text and the tool calls of the turn. If ctx ends first, it cancels the turn and waits
// a little for the harness to confirm.
func (h *Harness) Prompt(ctx context.Context, text string) (Turn, error) {
	h.cl.beginTurn()
	stop, err := h.prompt(ctx, text)
	reply, tools := h.cl.endTurn()
	return Turn{Stop: stop, Reply: reply, Tools: tools}, err
}

func (h *Harness) prompt(ctx context.Context, text string) (acp.StopReason, error) {
	type result struct {
		r   acp.PromptResponse
		err error
	}
	res := make(chan result, 1)
	pctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	go func() {
		r, err := h.conn.Prompt(pctx, acp.PromptRequest{SessionId: h.sid, Prompt: []acp.ContentBlock{acp.TextBlock(text)}})
		res <- result{r, err}
	}()
	select {
	case r := <-res:
		return r.r.StopReason, r.err
	case <-h.done:
		return "", h.ExitError()
	case <-ctx.Done():
	}
	_ = h.conn.Cancel(context.Background(), acp.CancelNotification{SessionId: h.sid})
	select {
	case r := <-res:
		return r.r.StopReason, ctx.Err()
	case <-h.done:
	case <-time.After(3 * time.Second):
	}
	return acp.StopReasonCancelled, ctx.Err()
}

// call runs f and gives up when the harness exits.
func (h *Harness) call(ctx context.Context, f func(context.Context) (any, error)) (any, error) {
	type result struct {
		v   any
		err error
	}
	res := make(chan result, 1)
	go func() {
		v, err := f(ctx)
		res <- result{v, err}
	}()
	select {
	case r := <-res:
		return r.v, r.err
	case <-h.done:
		return nil, h.ExitError()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ExitError returns the error with which the harness stopped.
func (h *Harness) ExitError() error {
	if h.err != nil {
		return fmt.Errorf("the harness stopped: %w", h.err)
	}
	return errors.New("the harness stopped")
}

// Done is closed when the harness process has exited.
func (h *Harness) Done() <-chan struct{} { return h.done }

// Stop ends the harness: it closes its stdin, then sends SIGTERM and at last SIGKILL to its
// process group.
func (h *Harness) Stop() {
	_ = h.stdin.Close()
	pgid := -h.cmd.Process.Pid
	for _, step := range []struct {
		wait time.Duration
		sig  syscall.Signal
	}{{3 * time.Second, syscall.SIGTERM}, {2 * time.Second, syscall.SIGKILL}} {
		select {
		case <-h.done:
			_ = syscall.Kill(pgid, syscall.SIGKILL) // children that are left
			return
		case <-time.After(step.wait):
		}
		_ = syscall.Kill(pgid, step.sig)
	}
	<-h.done
}

// toolInfo is what the client knows of a tool call from session/update.
type toolInfo struct {
	title string
	kind  acp.ToolKind
	paths []string // the files and folders that the call names
}

// acpClient is the client side of ACP: it answers the requests of the harness.
type acpClient struct {
	logf  func(string, ...any)
	allow Rule

	mu    sync.Mutex
	tools map[acp.ToolCallId]toolInfo
	text  strings.Builder // the agent's reply in the current turn
	calls []string        // the titles of the tool calls in the current turn
	// onTool learns of every new tool call; see OnToolCall.
	onTool func(title string, kind acp.ToolKind)
}

var _ acp.Client = (*acpClient)(nil)

func (c *acpClient) beginTurn() {
	c.mu.Lock()
	c.text.Reset()
	c.calls = nil
	c.mu.Unlock()
}

// endTurn returns the reply text and the tool calls of the turn.
func (c *acpClient) endTurn() (string, []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, calls := strings.TrimSpace(c.text.String()), c.calls
	c.text.Reset()
	c.calls = nil
	return t, calls
}

func (c *acpClient) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	u := n.Update
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case u.AgentMessageChunk != nil:
		if t := u.AgentMessageChunk.Content.Text; t != nil {
			c.text.WriteString(t.Text)
		}
	case u.ToolCall != nil:
		c.tools[u.ToolCall.ToolCallId] = toolInfo{title: u.ToolCall.Title, kind: u.ToolCall.Kind,
			paths: toolPaths(u.ToolCall.Locations, u.ToolCall.RawInput)}
		c.calls = append(c.calls, u.ToolCall.Title)
		if c.onTool != nil {
			c.onTool(u.ToolCall.Title, u.ToolCall.Kind)
		}
		c.logf("tool call %s: %s", u.ToolCall.ToolCallId, u.ToolCall.Title)
	case u.ToolCallUpdate != nil:
		ti := c.tools[u.ToolCallUpdate.ToolCallId]
		if u.ToolCallUpdate.Title != nil {
			ti.title = *u.ToolCallUpdate.Title
		}
		if u.ToolCallUpdate.Kind != nil {
			ti.kind = *u.ToolCallUpdate.Kind
		}
		if p := toolPaths(u.ToolCallUpdate.Locations, u.ToolCallUpdate.RawInput); len(p) > 0 {
			ti.paths = p
		}
		c.tools[u.ToolCallUpdate.ToolCallId] = ti
		if s := u.ToolCallUpdate.Status; s != nil && (*s == acp.ToolCallStatusCompleted || *s == acp.ToolCallStatusFailed) {
			c.logf("tool call %s %s", u.ToolCallUpdate.ToolCallId, *s)
		}
	}
	return nil
}

// RequestPermission answers by the permission rule: an allowed tool gets an allow option, every
// other tool a reject option (dec-agent-runner-delivery).
func (c *acpClient) RequestPermission(_ context.Context, p acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	c.mu.Lock()
	ti := c.tools[p.ToolCall.ToolCallId]
	c.mu.Unlock()
	if p.ToolCall.Title != nil {
		ti.title = *p.ToolCall.Title
	}
	if p.ToolCall.Kind != nil {
		ti.kind = *p.ToolCall.Kind
	}
	if paths := toolPaths(p.ToolCall.Locations, p.ToolCall.RawInput); len(paths) > 0 {
		ti.paths = paths
	}
	allowed := c.allow.allows(ti.title, ti.kind) || c.allow.allowsRead(ti.kind, ti.paths)
	want := []acp.PermissionOptionKind{acp.PermissionOptionKindRejectOnce, acp.PermissionOptionKindRejectAlways}
	verb := "rejected"
	if allowed {
		want = []acp.PermissionOptionKind{acp.PermissionOptionKindAllowOnce, acp.PermissionOptionKindAllowAlways}
		verb = "allowed"
	}
	for _, k := range want {
		for _, o := range p.Options {
			if o.Kind == k {
				c.logf("permission %s: %q (%s)", verb, ti.title, ti.kind)
				return acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{
					Selected: &acp.RequestPermissionOutcomeSelected{OptionId: o.OptionId}}}, nil
			}
		}
	}
	c.logf("permission cancelled: %q (%s): no option to %s it", ti.title, ti.kind, strings.TrimSuffix(verb, "ed"))
	return acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{Cancelled: &acp.RequestPermissionOutcomeCancelled{}}}, nil
}

var errNoCapability = errors.New("the agent runner offers no file system and no terminal")

func (c *acpClient) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, errNoCapability
}

func (c *acpClient) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, errNoCapability
}

func (c *acpClient) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, errNoCapability
}

func (c *acpClient) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, errNoCapability
}

func (c *acpClient) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, errNoCapability
}

func (c *acpClient) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, errNoCapability
}

func (c *acpClient) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, errNoCapability
}

// Rule decides which tool calls of the harness the runner allows.
type Rule struct {
	// Globs are patterns of the user ("*" matches any text), matched against the title of the
	// tool call without regard to case. With no globs, the default rule applies.
	Globs []string
	// Also are patterns that allow a tool call in addition to the rule above, for example the
	// tools that the definition of a team agent names. The office tools stay allowed by the default
	// rule.
	Also []string
	// Read are folders, for example the skills that the runner hands to the harness. A call of
	// kind read is allowed if every path it names lies in one of them, after all symbolic links.
	// This holds with and without Globs.
	Read []string
	// Cwd is the working directory of the harness: relative paths of a call start there.
	Cwd string
}

// officeTool matches the title of a call of an office tool, as harnesses name MCP tools: the
// server name "office", a separator and the tool name, for example "mcp__office__utterance_say"
// or "office_utterance_say".
var officeTool = regexp.MustCompile(`(?i)(^|[^a-z0-9])office[_\W]+(meeting|utterance|signal|hand|minutes|stage|slides|document|decision|note|task|session|ingest)_[a-z_]+|(^|[^a-z0-9])office[_\W]+whoami`)

// allows reports whether a tool call with this title and kind is allowed. The default rule
// allows the office tools only, and never a tool that executes, edits, deletes or moves.
func (r Rule) allows(title string, kind acp.ToolKind) bool {
	for _, g := range append(append([]string(nil), r.Globs...), r.Also...) {
		if globMatch(strings.ToLower(g), strings.ToLower(title)) {
			return true
		}
	}
	if len(r.Globs) == 0 {
		switch kind {
		case acp.ToolKindExecute, acp.ToolKindEdit, acp.ToolKindDelete, acp.ToolKindMove:
			return false
		}
		return officeTool.MatchString(title)
	}
	return false
}

// globMatch matches s against a pattern in which "*" stands for any text.
func globMatch(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(s, p)
		if i < 0 {
			return false
		}
		s = s[i+len(p):]
	}
	return strings.HasSuffix(s, parts[len(parts)-1])
}

// pathKeys are the keys of the raw input of a tool call that name a file or folder, as harnesses
// write them: Kiro ("path" in each of its "operations"), Claude Code ("file_path") and others.
var pathKeys = map[string]bool{"path": true, "paths": true, "file_path": true, "filePath": true, "dir": true, "directory": true}

// toolPaths returns the paths that a tool call names: its locations and the values of pathKeys
// anywhere in its raw input.
func toolPaths(locs []acp.ToolCallLocation, raw any) []string {
	var out []string
	for _, l := range locs {
		out = append(out, l.Path)
	}
	var walk func(v any, key string)
	walk = func(v any, key string) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				walk(x, k)
			}
		case []any:
			for _, x := range v {
				walk(x, key)
			}
		case string:
			if pathKeys[key] {
				out = append(out, v)
			}
		}
	}
	walk(raw, "")
	return out
}

// allowsRead reports whether a call of kind read names only paths inside the folders of r.Read.
// A path that does not exist, or that leads out of the folder through a link, is not inside.
func (r Rule) allowsRead(kind acp.ToolKind, paths []string) bool {
	if kind != acp.ToolKindRead || len(paths) == 0 || len(r.Read) == 0 {
		return false
	}
	for _, p := range paths {
		if !r.inRead(p) {
			return false
		}
	}
	return true
}

func (r Rule) inRead(p string) bool {
	if p == "" {
		return false
	}
	if !filepath.IsAbs(p) {
		if r.Cwd == "" {
			return false
		}
		p = filepath.Join(r.Cwd, p)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return false
	}
	for _, dir := range r.Read {
		d, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(d, real); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
