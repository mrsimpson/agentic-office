package agentrunner

// The extra MCP servers of a run (dec-agent-mcp-servers) and the startup command. Both come from
// the configuration of the launcher. The runner knows no product: it hands the servers to the
// harness as they are and runs the command as it is.

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

// The kinds of an MCP server.
const (
	MCPStdio = "stdio"
	MCPHTTP  = "http"
	MCPSSE   = "sse"
)

// officeServerName is the name of the MCP server of the office; an extra server may not use it.
const officeServerName = "office"

// MCPServer is one extra MCP server for the harness. A local server (MCPStdio) has a command,
// its arguments and its environment. A remote server (MCPHTTP or MCPSSE) has a URL and headers.
type MCPServer struct {
	Name    string
	Kind    string
	Command string
	Args    []string
	Env     map[string]string
	URL     string
	Headers map[string]string
}

// mcpServers turns the extra servers into the ACP form, in the order of their names. A name
// twice or the name of the office is an error.
func mcpServers(in []MCPServer) ([]acp.McpServer, error) {
	seen := map[string]bool{officeServerName: true}
	var out []acp.McpServer
	for _, s := range in {
		if s.Name == "" {
			return nil, fmt.Errorf("an MCP server has no name")
		}
		if seen[strings.ToLower(s.Name)] {
			return nil, fmt.Errorf("the MCP server name %q is taken or reserved", s.Name)
		}
		seen[strings.ToLower(s.Name)] = true
		switch s.Kind {
		case MCPStdio, "":
			if s.Command == "" {
				return nil, fmt.Errorf("the MCP server %q has no command", s.Name)
			}
			args := s.Args
			if args == nil {
				args = []string{}
			}
			out = append(out, acp.McpServer{Stdio: &acp.McpServerStdio{Name: s.Name, Command: s.Command, Args: args, Env: envVars(s.Env)}})
		case MCPHTTP:
			out = append(out, acp.McpServer{Http: &acp.McpServerHttpInline{Name: s.Name, Type: "http", Url: s.URL, Headers: headers(s.Headers)}})
		case MCPSSE:
			out = append(out, acp.McpServer{Sse: &acp.McpServerSseInline{Name: s.Name, Type: "sse", Url: s.URL, Headers: headers(s.Headers)}})
		default:
			return nil, fmt.Errorf("the MCP server %q has the unknown kind %q", s.Name, s.Kind)
		}
	}
	return out, nil
}

func envVars(m map[string]string) []acp.EnvVariable {
	out := []acp.EnvVariable{}
	for _, k := range sortedKeys(m) {
		out = append(out, acp.EnvVariable{Name: k, Value: m[k]})
	}
	return out
}

func headers(m map[string]string) []acp.HttpHeader {
	out := []acp.HttpHeader{}
	for _, k := range sortedKeys(m) {
		out = append(out, acp.HttpHeader{Name: k, Value: m[k]})
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// defaultStartupTimeout ends a startup command that has no timeout of its own.
const defaultStartupTimeout = 2 * time.Minute

// runStartup runs the startup command of the options, if there is one, and waits for it. Its
// output goes to the log of the runner. A failure or a timeout is a warning and the run goes on:
// the harness may work without what the command prepares. The command runs in its own process
// group, so that a timeout also ends its children.
func runStartup(ctx context.Context, o Options, logf func(string, ...any)) {
	if len(o.Startup) == 0 {
		return
	}
	timeout := o.StartupTimeout
	if timeout <= 0 {
		timeout = defaultStartupTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, o.Startup[0], o.Startup[1:]...)
	cmd.Dir = o.Cwd
	cmd.Stdout, cmd.Stderr = o.Stderr, o.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	logf("startup: %s", strings.Join(o.Startup, " "))
	switch err := cmd.Run(); {
	case err == nil:
		logf("startup: done")
	case ctx.Err() == context.DeadlineExceeded:
		logf("WARNING: the startup command did not end within %s and was stopped; starting the harness anyway", timeout)
	case ctx.Err() != nil:
		// The run ends; nothing to say.
	default:
		logf("WARNING: the startup command failed: %v; starting the harness anyway", err)
	}
}
