// Command acpdouble is a test double of an agent harness that speaks the Agent Client Protocol
// (ACP) on stdin and stdout. The tests of the agent runner start it instead of Claude Code,
// opencode or Kiro. It calls no model.
//
// It writes the raw JSON-RPC itself, without an ACP library, so it checks the runner against
// the protocol and not against the library that the runner uses.
//
// What it does:
//
//   - initialize: answers with protocol version 1. If ACP_DOUBLE_MCP_HTTP is set, it announces
//     that it can use MCP servers over HTTP; otherwise it announces no MCP transport but stdio.
//   - session/new: connects to the first MCP server of the request as an MCP client.
//   - session/prompt: records the prompt and follows instructions in its text, in order:
//     `please say "TEXT"` asks for permission for the office tool utterance_say and, if
//     allowed, calls it with TEXT; `please run "CMD"` asks for permission for a shell command
//     (kind execute) and never runs it; `please reply "TEXT"` streams TEXT as the agent's reply
//     in its chat; `please always reply "TEXT"` streams TEXT at the end of this and every later
//     prompt; `please read "PATH"` and `please write "PATH"` read or create that file itself, as a
//     harness does with its own tools, and record whether it could; `please look "PATH"` asks for
//     permission for a read tool of the harness (kind read, the path in its raw input as Kiro
//     sends it) and records the answer; `please dial "HOST:PORT"` opens
//     a TCP connection to that address and records whether it could; `please fetch "URL"` sends
//     a GET request with the HTTP client of Go, which uses the proxy of the environment as the
//     harnesses do, and records whether any answer came back (also an error status or a redirect, which it does not follow); `please call TOOL {JSON}` asks for permission for the office tool TOOL and, if
//     allowed, calls it with the JSON object as its arguments; `please wait DURATION` sleeps, so the agent is busy; `please hold` records
//     "hold" and waits until the file ACP_DOUBLE_RELEASE exists; `please crash` records "crash"
//     and exits at once, without an answer, as a harness does when its model service fails. If the
//     file ACP_DOUBLE_CRASH_MARKER is set, it crashes only when that file does not exist, and
//     creates it first: the harness that the runner starts again does not crash. Then it ends the
//     turn. Without `please reply`, the turn has no reply text.
//   - session/cancel: ends a waiting prompt with the stop reason cancelled.
//   - End of stdin: records "exit" and exits.
//
// It stands in for a kind of harness (dec-agent-harness-kinds) too: `--version` prints
// "acpdouble <ACP_DOUBLE_VERSION>" (default 1.0.0) and exits; `chat --no-interactive --list-models`, with which the
// runner renews the login of Kiro, records "list_models" and exits; any other arguments (such as
// `acp --port N`) are recorded in the record "start".
//
// Every step is one JSON line in the file ACP_DOUBLE_RECORD: {"kind": …, …}.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type message struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type double struct {
	outMu   sync.Mutex
	out     *os.File
	recMu   sync.Mutex
	rec     *os.File
	nextID  int
	pendMu  sync.Mutex
	pending map[string]chan message
	mcp     *mcp.ClientSession
	cancel  chan struct{} // closed by session/cancel for the running prompt
	cmu     sync.Mutex
	prompts int
	always  string // a reply for every prompt, from `please always reply`
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		v := os.Getenv("ACP_DOUBLE_VERSION")
		if v == "" {
			v = "1.0.0"
		}
		fmt.Println("acpdouble " + v)
		return
	}
	d := &double{out: os.Stdout, pending: map[string]chan message{}}
	if p := os.Getenv("ACP_DOUBLE_RECORD"); p != "" {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			fmt.Fprintln(os.Stderr, "acpdouble:", err)
			os.Exit(1)
		}
		d.rec = f
	}
	if len(os.Args) > 3 && os.Args[1] == "chat" && os.Args[2] == "--no-interactive" && os.Args[3] == "--list-models" {
		d.record(map[string]any{"kind": "list_models"})
		fmt.Println("* auto")
		return
	}
	env := map[string]string{}
	for _, n := range []string{"OPENCODE_CONFIG_CONTENT", "XDG_CONFIG_HOME", "OPENCODE_DB", "OPENCODE_TEST_HOME", "OPENCODE_DISABLE_PROJECT_CONFIG", "ACP_DOUBLE_UNSET_ME"} {
		if v, ok := os.LookupEnv(n); ok {
			env[n] = v
		}
	}
	d.record(map[string]any{"kind": "start", "args": os.Args[1:], "env": env, "pid": os.Getpid(), "aws_config": os.Getenv("AWS_CONFIG_FILE"), "aws_credentials": os.Getenv("AWS_SHARED_CREDENTIALS_FILE")})
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var m message
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			d.record(map[string]any{"kind": "bad_json", "line": sc.Text()})
			continue
		}
		switch {
		case m.Method != "" && m.ID != nil:
			go d.handle(m)
		case m.Method != "":
			d.notify(m)
		case m.ID != nil:
			d.pendMu.Lock()
			ch := d.pending[string(*m.ID)]
			delete(d.pending, string(*m.ID))
			d.pendMu.Unlock()
			if ch != nil {
				ch <- m
			}
		}
	}
	if d.mcp != nil {
		_ = d.mcp.Close()
	}
	d.record(map[string]any{"kind": "exit"})
}

func (d *double) record(v map[string]any) {
	if d.rec == nil {
		return
	}
	v["time"] = time.Now().UTC().Format(time.RFC3339Nano)
	b, _ := json.Marshal(v)
	d.recMu.Lock()
	defer d.recMu.Unlock()
	_, _ = d.rec.Write(append(b, '\n'))
}

func (d *double) send(m message) {
	m.JSONRPC = "2.0"
	b, _ := json.Marshal(m)
	d.outMu.Lock()
	defer d.outMu.Unlock()
	_, _ = d.out.Write(append(b, '\n'))
}

func (d *double) reply(id *json.RawMessage, result any) {
	b, _ := json.Marshal(result)
	d.send(message{ID: id, Result: b})
}

func (d *double) replyError(id *json.RawMessage, code int, msg string) {
	m := message{ID: id}
	m.Error = &struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}{code, msg}
	d.send(m)
}

// request sends a request to the client and waits for its answer.
func (d *double) request(method string, params any) (message, error) {
	d.pendMu.Lock()
	d.nextID++
	id := json.RawMessage(fmt.Sprintf(`"double-%d"`, d.nextID))
	ch := make(chan message, 1)
	d.pending[string(id)] = ch
	d.pendMu.Unlock()
	b, _ := json.Marshal(params)
	d.send(message{ID: &id, Method: method, Params: b})
	select {
	case m := <-ch:
		if m.Error != nil {
			return m, fmt.Errorf("%s: %d %s", method, m.Error.Code, m.Error.Message)
		}
		return m, nil
	case <-time.After(30 * time.Second):
		return message{}, fmt.Errorf("%s: no answer", method)
	}
}

func (d *double) notify(m message) {
	if m.Method == "session/cancel" {
		d.record(map[string]any{"kind": "cancel"})
		d.cmu.Lock()
		if d.cancel != nil {
			close(d.cancel)
			d.cancel = nil
		}
		d.cmu.Unlock()
	}
}

func (d *double) handle(m message) {
	switch m.Method {
	case "initialize":
		var p map[string]any
		_ = json.Unmarshal(m.Params, &p)
		d.record(map[string]any{"kind": "initialize", "params": p})
		caps := map[string]any{}
		if os.Getenv("ACP_DOUBLE_MCP_HTTP") != "" {
			caps["mcpCapabilities"] = map[string]any{"http": true}
		}
		d.reply(m.ID, map[string]any{"protocolVersion": 1, "agentCapabilities": caps,
			"agentInfo": map[string]any{"name": "acpdouble", "version": "1"}, "authMethods": []any{}})
	case "session/new":
		var p struct {
			Cwd        string `json:"cwd"`
			McpServers []struct {
				Name    string   `json:"name"`
				Command string   `json:"command"`
				Args    []string `json:"args"`
				Env     []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"env"`
			} `json:"mcpServers"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			d.replyError(m.ID, -32602, err.Error())
			return
		}
		var raw map[string]any
		_ = json.Unmarshal(m.Params, &raw)
		d.record(map[string]any{"kind": "session/new", "params": raw})
		if len(p.McpServers) > 0 {
			s := p.McpServers[0]
			cmd := exec.Command(s.Command, s.Args...)
			cmd.Env = os.Environ()
			for _, e := range s.Env {
				cmd.Env = append(cmd.Env, e.Name+"="+e.Value)
			}
			cmd.Stderr = os.Stderr
			cs, err := mcp.NewClient(&mcp.Implementation{Name: "acpdouble", Version: "1"}, nil).
				Connect(context.Background(), &mcp.CommandTransport{Command: cmd}, nil)
			if err != nil {
				d.record(map[string]any{"kind": "mcp_error", "error": err.Error()})
				d.replyError(m.ID, -32603, "MCP server: "+err.Error())
				return
			}
			d.mcp = cs
		}
		d.reply(m.ID, map[string]any{"sessionId": "double-session"})
	case "session/prompt":
		d.prompt(m)
	default:
		d.replyError(m.ID, -32601, "method not found: "+m.Method)
	}
}

var instruction = regexp.MustCompile(`please (say|run|reply|always reply|read|write|dial|fetch|look) "([^"]*)"|please wait ([0-9a-z.]+)|please (hold|crash)|please call ([a-z_]+) (\{[^\n]*\})`)

func (d *double) prompt(m message) {
	var p struct {
		SessionID string `json:"sessionId"`
		Prompt    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"prompt"`
	}
	_ = json.Unmarshal(m.Params, &p)
	var text strings.Builder
	for _, b := range p.Prompt {
		if b.Type == "text" {
			text.WriteString(b.Text)
		}
	}
	d.cmu.Lock()
	d.prompts++
	n := d.prompts
	cancel := make(chan struct{})
	d.cancel = cancel
	d.cmu.Unlock()
	d.record(map[string]any{"kind": "prompt", "n": n, "session": p.SessionID, "text": text.String()})

	stop := "end_turn"
	for _, in := range instruction.FindAllStringSubmatch(text.String(), -1) {
		switch {
		case in[1] == "say":
			d.tool(n, "mcp__office__utterance_say", "other", map[string]any{"text": in[2]})
		case in[5] != "":
			var args map[string]any
			if err := json.Unmarshal([]byte(in[6]), &args); err != nil {
				d.record(map[string]any{"kind": "bad_call", "text": in[6], "error": err.Error()})
				continue
			}
			d.tool(n, "mcp__office__"+in[5], "other", args)
		case in[1] == "read":
			b, err := os.ReadFile(in[2])
			d.record(map[string]any{"kind": "read", "path": in[2], "ok": err == nil, "size": len(b), "error": errText(err)})
		case in[1] == "write":
			err := os.WriteFile(in[2], []byte("written by the harness\n"), 0o600)
			d.record(map[string]any{"kind": "write", "path": in[2], "ok": err == nil, "error": errText(err)})
		case in[1] == "dial":
			c, err := net.DialTimeout("tcp", in[2], 5*time.Second)
			if c != nil {
				_ = c.Close()
			}
			d.record(map[string]any{"kind": "dial", "address": in[2], "ok": err == nil, "error": errText(err)})
		case in[1] == "fetch":
			// A redirect is an answer: it is not followed, since its target is another host.
			c := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			resp, err := c.Get(in[2])
			status := 0
			if resp != nil {
				status = resp.StatusCode
				_ = resp.Body.Close()
			}
			d.record(map[string]any{"kind": "fetch", "url": in[2], "ok": err == nil, "status": status, "error": errText(err)})
		case in[1] == "look":
			d.tool(n, "Reading "+filepath.Base(in[2]), "read", map[string]any{"operations": []any{map[string]any{"mode": "Line", "path": in[2]}}})
		case in[1] == "run":
			d.tool(n, "Run "+in[2], "execute", map[string]any{"command": in[2]})
		case in[1] == "always reply":
			d.cmu.Lock()
			d.always = in[2]
			d.cmu.Unlock()
		case in[1] == "reply":
			d.sendUpdate(p.SessionID, map[string]any{"sessionUpdate": "agent_message_chunk",
				"content": map[string]any{"type": "text", "text": in[2]}})
		case in[4] == "crash":
			if m := os.Getenv("ACP_DOUBLE_CRASH_MARKER"); m != "" {
				if _, err := os.Stat(m); err == nil {
					continue // it crashed before
				}
				_ = os.WriteFile(m, nil, 0o600)
			}
			d.record(map[string]any{"kind": "crash", "n": n})
			os.Exit(3)
		case in[4] == "hold":
			d.record(map[string]any{"kind": "hold", "n": n})
			release := os.Getenv("ACP_DOUBLE_RELEASE")
		hold:
			for release != "" {
				if _, err := os.Stat(release); err == nil {
					break
				}
				select {
				case <-time.After(20 * time.Millisecond):
				case <-cancel:
					stop = "cancelled"
					break hold
				}
			}
		case in[3] != "":
			dur, err := time.ParseDuration(in[3])
			if err != nil {
				continue
			}
			select {
			case <-time.After(dur):
			case <-cancel:
				stop = "cancelled"
			}
		}
	}
	d.cmu.Lock()
	always := d.always
	d.cmu.Unlock()
	if always != "" {
		d.sendUpdate(p.SessionID, map[string]any{"sessionUpdate": "agent_message_chunk",
			"content": map[string]any{"type": "text", "text": always}})
	}
	d.record(map[string]any{"kind": "prompt_end", "n": n, "stop": stop})
	d.reply(m.ID, map[string]any{"stopReason": stop})
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (d *double) sendUpdate(sid string, update map[string]any) {
	b, _ := json.Marshal(map[string]any{"sessionId": sid, "update": update})
	d.send(message{Method: "session/update", Params: b})
}

// tool announces a tool call, asks for permission and, for an allowed office tool, calls it.
func (d *double) tool(n int, title, kind string, input map[string]any) {
	id := fmt.Sprintf("call-%d-%d", n, time.Now().UnixNano())
	d.sendUpdate("double-session", map[string]any{"sessionUpdate": "tool_call", "toolCallId": id, "title": title,
		"kind": kind, "status": "pending", "rawInput": input})
	res, err := d.request("session/request_permission", map[string]any{
		"sessionId": "double-session",
		"toolCall":  map[string]any{"toolCallId": id, "title": title, "kind": kind, "rawInput": input},
		"options": []map[string]any{
			{"optionId": "allow", "name": "Allow once", "kind": "allow_once"},
			{"optionId": "reject", "name": "Reject", "kind": "reject_once"},
		},
	})
	outcome := ""
	if err != nil {
		outcome = "error: " + err.Error()
	} else {
		var r struct {
			Outcome struct {
				Outcome  string `json:"outcome"`
				OptionID string `json:"optionId"`
			} `json:"outcome"`
		}
		_ = json.Unmarshal(res.Result, &r)
		outcome = r.Outcome.Outcome + ":" + r.Outcome.OptionID
	}
	rec := map[string]any{"kind": "permission", "n": n, "title": title, "toolKind": kind, "outcome": outcome}
	if outcome == "selected:allow" && kind != "execute" && d.mcp != nil {
		name := title[strings.LastIndex(title, "__")+2:]
		r, err := d.mcp.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: input})
		switch {
		case err != nil:
			rec["toolError"] = err.Error()
		case r.IsError:
			rec["toolError"] = r.Content[0].(*mcp.TextContent).Text
		default:
			rec["toolResult"] = r.Content[0].(*mcp.TextContent).Text
		}
	}
	d.record(rec)
	status := "completed"
	if outcome != "selected:allow" {
		status = "failed"
	}
	d.sendUpdate("double-session", map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": id, "status": status})
}
