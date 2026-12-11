package cli

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"strings"
	"time"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
)

// AgentOptions are what the agent runner (bb-agent-runner) needs from the CLI.
type AgentOptions struct {
	Config  coreapi.Config
	Session string
	// Task is the one task of a run without a session (dec-agent-task-mode). Session and Task
	// exclude each other; with a Task, the wake strategy and its model are unused.
	Task    string
	Role    string
	Harness AgentHarness // the kind of the harness and the settings of the launcher for it
	Allow   []string     // patterns of tool calls to allow; empty: the office tools only
	// AlsoAllow are patterns of tool calls to allow in addition, for the tools that the
	// definition of a team agent names.
	AlsoAllow []string
	Cwd       string
	// Sandbox is SandboxNono or SandboxOff (agent.sandbox, --sandbox; dec-agent-sandbox).
	Sandbox string
	// SandboxAllow and SandboxRead add paths to the sandbox (agent.sandbox-allow, agent.sandbox-read).
	SandboxAllow, SandboxRead, SandboxHosts []string
	Office                                  string // this binary, for the MCP server of the harness
	Version                                 string
	Stderr                                  io.Writer
	// Wake is the wake strategy (dec-agent-runner-delivery): WakeTurnEnd, WakeLLM or
	// WakeDecisionModel.
	Wake string
	// The model of the strategies llm and decision-model (dec-byo-decision-model): for llm a
	// command, or an OpenAI-compatible base URL with a model; for decision-model the full URL of
	// a System One endpoint with a model. The key is optional.
	DecideCommand   string
	DecideURL       string
	DecideModel     string
	DecideKey       string
	DecideThreshold float64
	DecideTimeout   time.Duration
	// TokenCheck is how often the runner of a team agent renews the token file of the agent. It
	// has no effect for a personal agent.
	TokenCheck time.Duration
	// MCP are more MCP servers for the harness (agent.mcp). They come from the configuration of the
	// launcher only, never from the definition of a team agent (dec-agent-mcp-servers).
	MCP []MCPServer
	// Startup is a command (no shell) that the runner runs once in the working directory before it
	// starts the harness (agent.startup). It comes from the configuration of the launcher only.
	Startup        []string
	StartupTimeout time.Duration
}

// The values of --sandbox (agent.sandbox) (dec-agent-sandbox).
const (
	SandboxNono = "nono"
	SandboxOff  = "off"
)

// CheckAgent is the hook that checks that the sandbox is usable and that the runner can run the
// harness in it, before the command does anything else. The wiring of the participant client sets
// it, so that the CLI does not depend on the runner. It returns an error that says what to do.
var CheckAgent func(ctx context.Context, sandbox string, h AgentHarness) error

// The wake strategies of --wake.
const (
	WakeTurnEnd       = "turn-end"
	WakeLLM           = "llm"
	WakeDecisionModel = "decision-model"
)

// EnvDecideKey is the default environment variable that holds the key of the model's endpoint,
// so that the key is neither on the command line nor in a file. A configuration file can name
// another variable (agent.wake.key-env).
const EnvDecideKey = "OFFICE_DECIDE_KEY"

// EnvSession is the environment variable of the session.
const EnvSession = "OFFICE_SESSION"

// RunAgent is the hook for the agent runner (client/agentrunner). The wiring of the participant
// client (client/) sets it, so that the CLI does not depend on the runner.
var RunAgent func(ctx context.Context, opts AgentOptions) error

// stringList is a flag that may be given several times.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// agentFlags maps the flags of "office agent run" to the keys of the configuration files.
var agentFlags = []struct{ flag, key string }{
	{"session", keySession}, {"harness", keyHarness}, {"role", keyRole}, {"role-file", keyRoleFile}, {"allow", keyAllow},
	{"cwd", keyCwd}, {"sandbox", keySandbox}, {"wake", keyStrategy}, {"decide-cmd", keyCommand},
	{"decide-url", keyURL}, {"decide-model", keyModel}, {"decide-threshold", keyThreshold},
	{"decide-timeout", keyTimeout}, {"token-check", keyTokenCheck},
}

// flagOf returns the flag of a key, with its dashes, or the key if it has no flag.
func flagOf(key string) string {
	for _, f := range agentFlags {
		if f.key == key {
			return "--" + f.flag
		}
	}
	return key
}

// name names a key for an error: the flag if the value came from a flag, else the key and its
// source.
func (s settings) name(key string) string {
	st, ok := s[key]
	switch {
	case !ok:
		return flagOf(key) + " (" + key + ")"
	case st.Source.Kind == sourceFlag:
		return flagOf(key)
	}
	return key + " (" + st.Source.String() + ")"
}

// wakeFlags are the flags of "office agent run" that mean nothing without a session.
var wakeFlags = []string{"wake", "decide-cmd", "decide-url", "decide-model", "decide-threshold", "decide-timeout"}

// cmdAgentRun runs the agent runner: office agent run --session S [--role T | --role-file F]
// [--allow PATTERN]... [--cwd DIR] [--wake turn-end|llm|decision-model]
// [--decide-cmd CMD | --decide-url URL --decide-model M] [--decide-threshold P]
// [--decide-timeout D] [--token-check D] [--harness KIND]. Every option can also come from a
// configuration file (concept-client-configuration). With --task or --task-file instead of
// --session, it runs one task without a session (dec-agent-task-mode).
func cmdAgentRun(e *env, fs *flag.FlagSet) func([]string) error {
	harnessKind := fs.String("harness", "", "the kind of the harness: "+strings.Join(HarnessKinds, ", ")+"; the program and its settings come from harness/<kind>.yaml in the configuration folder (agent.harness)")
	role := fs.String("role", "", "the role of the agent, in plain words (agent.role)")
	roleFile := fs.String("role-file", "", "read the role from this file (agent.role-file)")
	var allow stringList
	fs.Var(&allow, "allow", "allow tool calls whose title matches this pattern (* is any text); repeatable; default: the office tools only (agent.allow)")
	cwd := fs.String("cwd", "", "working directory of the agent's session (default: the current directory) (agent.cwd)")
	sandbox := fs.String("sandbox", SandboxNono, "start the harness in a sandbox ("+SandboxNono+": the program nono in the version that the office names) or without one ("+SandboxOff+": the harness has the rights of your user) (agent.sandbox)")
	wake := fs.String("wake", WakeTurnEnd, "when to wake the agent: "+WakeTurnEnd+" (at each change of speaker), "+WakeLLM+" (a forwarding judge decides after each utterance) or "+WakeDecisionModel+" (a decision model decides after each utterance) (agent.wake.strategy)")
	decideCmd := fs.String("decide-cmd", "", "with --wake "+WakeLLM+": a shell command that reads the request as JSON on stdin and writes the answer as JSON on stdout (agent.wake.command)")
	decideURL := fs.String("decide-url", "", "with --wake "+WakeLLM+": base URL of an OpenAI-compatible API, for example http://127.0.0.1:11434/v1; with --wake "+WakeDecisionModel+": the full URL of a System One endpoint (key in "+EnvDecideKey+" or the variable that agent.wake.key-env names) (agent.wake.url)")
	decideModel := fs.String("decide-model", "", "the model name for --decide-url (agent.wake.model)")
	decideThreshold := fs.Float64("decide-threshold", 0.5, "with --wake "+WakeDecisionModel+": the probability from which an answer counts as yes (agent.wake.threshold)")
	decideTimeout := fs.Duration("decide-timeout", 10*time.Second, "after this time without an answer, a check of the model has failed (agent.wake.timeout)")
	tokenCheck := fs.Duration("token-check", 20*time.Second, "with a team agent: how often the runner renews the token of the agent, and so how soon it notices that the team agent was removed; usually there is no reason to change it (agent.token-check)")
	teamAgent := fs.String("team-agent", "", "run the team agent of this tenant with this ID: its role, tools and wake strategy come from its definition, and the agent writes as the team agent (see office help team-agent run)")
	confirm := fs.String("confirm", "", "with --team-agent: the version of the definition that you confirm, so that the runner does not ask")
	task := fs.String("task", "", "run this one task without a session: the agent gets the role and the task, ends its turn, and the runner stops (see office help agent run)")
	taskFile := fs.String("task-file", "", "read the task from this file; like --task")
	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		taskMode := set["task"] || set["task-file"]
		switch {
		case set["task"] && set["task-file"]:
			return usagef("give --task or --task-file, not both")
		case taskMode && set["session"]:
			return usagef("--task and --session exclude each other: a run with a task has no session")
		case taskMode && anySet(set, wakeFlags):
			return usagef("%s does not go with --task: a run without a session has no wake strategy", flagList(set, wakeFlags))
		case set["role"] && set["role-file"]:
			return usagef("give --role or --role-file, not both")
		case set["decide-cmd"] && set["decide-url"]:
			return usagef("give --decide-cmd or --decide-url, not both")
		case set["decide-threshold"] && (*decideThreshold <= 0 || *decideThreshold > 1):
			return usagef("--decide-threshold must be above 0 and at most 1")
		case set["decide-timeout"] && *decideTimeout <= 0:
			return usagef("--decide-timeout must be positive")
		case set["token-check"] && *tokenCheck <= 0:
			return usagef("--token-check must be positive")
		case set["team-agent"] && *teamAgent == "":
			return usagef("--team-agent needs the ID of a team agent")
		case set["confirm"] && !set["team-agent"]:
			return usagef("--confirm goes with --team-agent")
		case set["team-agent"] && (set["role"] || set["role-file"]):
			return usagef("a team agent has its role in its definition: give no --role and no --role-file")
		}
		if len(args) > 0 {
			return usagef("office agent run takes no command after --: name the kind of harness with --harness (%s); the program comes from harness/<kind>.yaml in the configuration folder", strings.Join(HarnessKinds, ", "))
		}
		if set["harness"] && !contains(HarnessKinds, *harnessKind) {
			return usagef("--harness must be %s", strings.Join(HarnessKinds, ", "))
		}
		if set["sandbox"] && *sandbox != SandboxNono && *sandbox != SandboxOff {
			return usagef("--sandbox must be %s or %s", SandboxNono, SandboxOff)
		}
		if _, ok := wakeKeys[*wake]; set["wake"] && !ok {
			return usagef("--wake must be %s, %s or %s", WakeTurnEnd, WakeLLM, WakeDecisionModel)
		}
		start, err := os.Getwd()
		if err != nil {
			return err
		}
		s, _, err := loadConfig(start)
		if err != nil {
			return err
		}
		if v := os.Getenv(EnvSession); v != "" {
			s.apply(layer{src: source{Kind: sourceEnv, From: EnvSession}, values: map[string]any{keySession: v}})
		}
		// The sandbox and the harness come first: a run that cannot have them does nothing, not even
		// ask for the confirmation of a team agent. Only the flags and the files set them (never a
		// definition).
		sandboxMode := s.str(keySandbox)
		if set["sandbox"] {
			sandboxMode = *sandbox
		}
		kind := s.str(keyHarness)
		if set["harness"] {
			kind = *harnessKind
		}
		if kind == "" {
			return usagef("no harness: name its kind with --harness or agent.harness in a configuration file (%s)", strings.Join(HarnessKinds, ", "))
		}
		harness, err := readHarnessFile(kind)
		if err != nil {
			return err
		}
		if CheckAgent == nil {
			return errors.New("this office binary has no agent runner")
		}
		if err := CheckAgent(e.ctx, sandboxMode, harness); err != nil {
			return err
		}
		agentCfg := e.cfg
		var teamAllow []string
		if *teamAgent != "" {
			if e.cfg.Tenant == "" {
				return usagef("a team agent belongs to a tenant: pass --tenant or set tenant in a configuration file")
			}
			c, err := e.client()
			if err != nil {
				return err
			}
			def, err := c.AgentDefinition(e.ctx, *teamAgent)
			if err != nil {
				return err
			}
			if err := confirmDefinition(e, def, *confirm); err != nil {
				return err
			}
			// A key that belongs to the team agent itself starts it without a human, for example on a
			// server: the runner joins with that key, as a personal agent does. Any other key is the
			// key of an agent launcher, who asks the hub for a token as the agent.
			if pid, err := c.ParticipantID(e.ctx); err != nil {
				return err
			} else if pid != def.Agent {
				agentCfg.TeamAgent, agentCfg.DefinitionVersion = def.Agent, def.Version
			}
			teamAllow = def.Allow
			values := map[string]any{keyRole: def.Role}
			if def.Strategy != "" {
				values[keyStrategy] = def.Strategy
			}
			if def.Threshold > 0 {
				values[keyThreshold] = def.Threshold
			}
			s.apply(layer{src: source{Kind: sourceDefinition, From: "the definition of the team agent " + def.Agent}, values: values})
		}
		flagValues := map[string]any{"session": e.session, "harness": *harnessKind, "role": *role, "role-file": *roleFile,
			"allow": []string(allow), "cwd": *cwd, "sandbox": *sandbox, "wake": *wake,
			"decide-cmd": *decideCmd, "decide-url": *decideURL, "decide-model": *decideModel,
			"decide-threshold": *decideThreshold, "decide-timeout": *decideTimeout,
			"token-check": *tokenCheck}
		for _, f := range agentFlags {
			if set[f.flag] {
				s.apply(layer{src: source{Kind: sourceFlag, From: "--" + f.flag}, values: map[string]any{f.key: flagValues[f.flag]}})
			}
		}
		// Without a session, the wake strategy and the session of a configuration file or of the
		// definition of a team agent mean nothing and are left out.
		session, taskText := s.str(keySession), ""
		if taskMode {
			session = ""
			if taskText, err = readTask(*task, *taskFile, set["task-file"]); err != nil {
				return err
			}
		} else if err := checkWake(s); err != nil {
			return err
		}
		if session == "" && !taskMode {
			return usagef("no session: pass --session, set %s or set agent.session in a configuration file; or run one task with --task or --task-file", EnvSession)
		}
		r := s.str(keyRole)
		if f := s.str(keyRoleFile); f != "" {
			b, err := os.ReadFile(f)
			if err != nil {
				return usagef("role file of %s: %v", s.name(keyRoleFile), err)
			}
			r = string(b)
		}
		keyEnv := s.str(keyKeyEnv)
		key := os.Getenv(keyEnv)
		// A run with a task has no wake strategy, so it needs no key for one.
		if key == "" && !taskMode && s[keyKeyEnv].Source.Kind != sourceDefault && s.has(keyURL) {
			return usagef("%s names the environment variable %s, which is not set", s.name(keyKeyEnv), keyEnv)
		}
		if RunAgent == nil {
			return errors.New("this office binary has no agent runner")
		}
		office, err := os.Executable()
		if err != nil {
			return err
		}
		threshold, _ := s[keyThreshold].Value.(float64)
		timeout, _ := s[keyTimeout].Value.(time.Duration)
		check, _ := s[keyTokenCheck].Value.(time.Duration)
		startupTimeout, _ := s[keyStartupTO].Value.(time.Duration)
		servers, err := mcpServers(s, lookupEnv)
		if err != nil {
			return err
		}
		return RunAgent(e.ctx, AgentOptions{MCP: servers, Startup: s.list(keyStartup), StartupTimeout: startupTimeout, Config: agentCfg, Session: session, Task: taskText, Role: r, Harness: harness,
			Allow: s.list(keyAllow), AlsoAllow: teamAllow, Cwd: s.str(keyCwd), Sandbox: s.str(keySandbox), SandboxAllow: s.list(keySandboxRW), SandboxRead: s.list(keySandboxR), SandboxHosts: s.list(keySandboxH), Office: office, Version: Version, Stderr: e.stderr,
			Wake: s.str(keyStrategy), DecideCommand: s.str(keyCommand), DecideURL: s.str(keyURL),
			DecideModel: s.str(keyModel), DecideKey: key, DecideThreshold: threshold, DecideTimeout: timeout, TokenCheck: check})
	}
}

// readTask returns the text of the task from --task or --task-file. The task must not be empty.
func readTask(task, file string, fromFile bool) (string, error) {
	if fromFile {
		b, err := os.ReadFile(file)
		if err != nil {
			return "", usagef("task file: %v", err)
		}
		task = string(b)
	}
	if strings.TrimSpace(task) == "" {
		return "", usagef("the task is empty: give the text of the task with --task or in the file of --task-file")
	}
	return task, nil
}

// anySet reports whether one of the flags was given.
func anySet(set map[string]bool, flags []string) bool {
	for _, f := range flags {
		if set[f] {
			return true
		}
	}
	return false
}

// flagList names the flags among flags that were given.
func flagList(set map[string]bool, flags []string) string {
	var out []string
	for _, f := range flags {
		if set[f] {
			out = append(out, "--"+f)
		}
	}
	return strings.Join(out, ", ")
}

// checkWake checks that the settings of the model fit the wake strategy. A setting that does
// not fit is an error when it comes from a flag. When it comes from a file, it is left out, so
// that a flag such as --wake turn-end can override the strategy of a file.
func checkWake(s settings) error {
	strategy := s.str(keyStrategy)
	for _, k := range s.unused() {
		if s[k].Source.Kind == sourceFlag {
			return usagef("%s does not go with the wake strategy %s of %s", flagOf(k), strategy, s.name(keyStrategy))
		}
		delete(s, k)
	}
	switch strategy {
	case WakeLLM:
		switch {
		case !s.has(keyCommand) && !s.has(keyURL):
			return usagef("the wake strategy %s of %s needs %s or %s", WakeLLM, s.name(keyStrategy), s.name(keyCommand), s.name(keyURL))
		case s.has(keyURL) && !s.has(keyModel):
			return usagef("%s needs %s", s.name(keyURL), s.name(keyModel))
		}
	case WakeDecisionModel:
		if !s.has(keyURL) || !s.has(keyModel) {
			return usagef("the wake strategy %s of %s needs %s and %s", WakeDecisionModel, s.name(keyStrategy), s.name(keyURL), s.name(keyModel))
		}
	}
	return nil
}
