package cli

// The extra MCP servers of an agent (agent.mcp, dec-agent-mcp-servers). An entry has the field
// names of mcp.json, so that a user can copy a server from the configuration of another tool.
// The settings hold the entries as keys of the form agent.mcp.<name>.<field>; this file turns
// them into a list of servers for the runner and checks them.

import (
	"os"
	"regexp"
	"sort"
	"strings"
)

// reservedMCPName is the name of the MCP server of the office itself.
const reservedMCPName = "office"

// The kinds of an MCP server.
const (
	MCPStdio = "stdio"
	MCPHTTP  = "http"
	MCPSSE   = "sse"
)

// MCPServer is one extra MCP server for the harness. A local server (MCPStdio) has a command, its
// arguments and its environment. A remote server (MCPHTTP or MCPSSE) has a URL and headers. The
// values of Env and Headers are final: a reference to an environment variable is resolved.
type MCPServer struct {
	Name    string
	Kind    string
	Command string
	Args    []string
	Env     map[string]string
	URL     string
	Headers map[string]string
}

// envReference is a value that is exactly a reference to a variable of the environment of the
// runner: ${NAME}. A file never holds a secret, so a secret goes in this way.
var envReference = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$`)

// mcpServers returns the servers of the settings s, by name, with references resolved by
// lookup. An entry that is incomplete, mixes a local and a remote server, or names a variable
// that is not set is an error that names the key and its source.
func mcpServers(s settings, lookup func(string) (string, bool)) ([]MCPServer, error) {
	names := map[string]bool{}
	for k := range s {
		if rest, ok := strings.CutPrefix(k, keyMCP+"."); ok {
			names[strings.SplitN(rest, ".", 2)[0]] = true
		}
	}
	var sorted []string
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	var out []MCPServer
	for _, n := range sorted {
		p := keyMCP + "." + n + "."
		srv := MCPServer{Name: n, Kind: s.str(p + "type"), Command: s.str(p + "command"),
			Args: s.list(p + "args"), URL: s.str(p + "url")}
		if srv.Kind == "" {
			srv.Kind = MCPStdio
			if srv.URL != "" && srv.Command == "" {
				return nil, usagef("%s: a remote server needs the key type, http or sse (the form of mcp.json)", s.name(p+"url"))
			}
		}
		switch srv.Kind {
		case MCPStdio:
			if srv.Command == "" {
				return nil, usagef("the MCP server %s of %s needs a command", n, keyMCP)
			}
			if srv.URL != "" || s.has(p+"headers") {
				return nil, usagef("%s: a local MCP server has a command; url and headers are for type http or sse", s.name(p+"command"))
			}
		case MCPHTTP, MCPSSE:
			if srv.URL == "" {
				return nil, usagef("%s: a remote MCP server needs a url", s.name(p+"type"))
			}
			if srv.Command != "" || len(srv.Args) > 0 || s.has(p+"env") {
				return nil, usagef("%s: a remote MCP server has a url; command, args and env are for a local server", s.name(p+"type"))
			}
		default:
			return nil, usagef("%s: want stdio, http or sse, got %q", s.name(p+"type"), srv.Kind)
		}
		var err error
		if srv.Env, err = resolveEnv(s, p+"env", lookup); err != nil {
			return nil, err
		}
		if srv.Headers, err = resolveEnv(s, p+"headers", lookup); err != nil {
			return nil, err
		}
		out = append(out, srv)
	}
	return out, nil
}

// resolveEnv returns the mapping of texts under key, with every value of the form ${NAME}
// replaced by the variable NAME of the environment. A variable that is not set is an error.
func resolveEnv(s settings, key string, lookup func(string) (string, bool)) (map[string]string, error) {
	in, _ := s[key].Value.(map[string]string)
	if len(in) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if m := envReference.FindStringSubmatch(v); m != nil {
			val, ok := lookup(m[1])
			if !ok || val == "" {
				return nil, usagef("%s, entry %s: the environment variable %s is not set", s.name(key), k, m[1])
			}
			v = val
		}
		out[k] = v
	}
	return out, nil
}

// lookupEnv reads a variable of the environment of the runner.
func lookupEnv(name string) (string, bool) { return os.LookupEnv(name) }
