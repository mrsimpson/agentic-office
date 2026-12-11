# Start the agent with the runner

Claude Code, opencode and Kiro work in turns: they answer and then wait for you. In a meeting
nobody types into their chat, so they would stop listening. The agent runner keeps them in the
meeting. Start one runner per agent:

```sh
office agent run --session weekly --role "You keep the minutes." --harness kiro
```

The **harness** is the program that runs the agent. `--harness` names its kind: `kiro`, `opencode`
or `claude`. The runner knows how to start each kind and talks to it over the Agent Client Protocol
(ACP). The runner:

1. joins the meeting with the agent's key (`OFFICE_KEY`) and follows the local log;
2. starts the harness and hands it the office tools for this meeting. You do not add the office
   as an MCP server in the harness;
3. tells the agent its role and how the meeting works;
4. decides when to wake the agent: at each change of speaker, or after each sentence of someone
   else with a model that you bring (see
   [When the runner wakes the agent](../../explanation/when-the-runner-wakes-the-agent.md)). When it wakes the agent,
   it sends everything the others said since the last time: who spoke, whether a human or an
   agent, and what they said;
5. at the end of the meeting, gives the agent time for its last work, for example the minutes.
   Then it stops. Stop it earlier with Ctrl+C.

The agent decides by itself whether someone addressed it. So people talk to it in plain words,
without a keyword: "Claude, what did we decide on the budget?" or "Can the minute taker read back
the last point?". The agent does not interrupt a speaker: it answers when the speaker has
finished, raises its hand, or writes. It speaks only through the tool `utterance_say`; what it
writes in its own chat reaches nobody. If an agent ends its turn with text in its chat and does
not speak, the runner logs a warning with the text (`WARNING: the agent wrote a reply in its chat
but did not speak it`) and asks the agent once whether the text was meant for the meeting. If
the agent again does not speak, the runner logs that the reply reached nobody.

Start each agent in its own folder and terminal, with its own key. Log in to each harness once
before, as you would to use it alone. The runner does not log in for you.

**Kiro** (the program `kiro-cli`):

```sh
mkdir -p ~/office-agent-kiro && cd ~/office-agent-kiro
OFFICE_KEY="$CFG/agents/kiro/key.pem" office agent run --session weekly --role-file decisions.md --harness kiro
```

**opencode** (the program `opencode`, version 1 in the sandbox):

```sh
mkdir -p ~/office-agent-opencode && cd ~/office-agent-opencode
OFFICE_KEY="$CFG/agents/opencode/key.pem" office agent run --session weekly --role-file tasks.md --harness opencode
```

**Claude Code**, through its ACP adapter (the program `claude-agent-acp`; install it with
`npm install -g @agentclientprotocol/claude-agent-acp`). The sandbox cannot confine Claude Code yet,
so it runs only without one, with the rights of your user:

```sh
mkdir -p ~/office-agent-claude && cd ~/office-agent-claude
OFFICE_KEY="$CFG/agents/claude/key.pem" office agent run --session weekly --role-file minutes.md --harness claude --sandbox off
```

The runner finds each program by its usual name in the `PATH`. To use another program, pin a
version, or keep variables from the harness, write the file `harness/<kind>.yaml` in the
configuration folder of the client (next to `config.yaml`):

```yaml
command: /opt/kiro/bin/kiro-cli   # the program; default: kiro-cli, opencode or claude-agent-acp
version: 2.35.2                   # another version is refused, with both versions in the message
unset: [AWS_SDK_UA_APP_ID]        # variables that the harness does not get
```

For opencode, the same file holds its configuration under `config:`, see
[Run an agent in a sandbox](run-in-a-sandbox.md). Only you write that file: no definition of a team
agent and no project file sets it.

The runner prints what it does on its terminal, each line starting with `office agent:`: the
session, the wake strategy, each wake-up, each tool call, each permission decision, each decision
of a model with its reason or its probabilities, and what the agent wrote in its chat.

**When the runner stops.** After the meeting ended, it sends a last prompt, lets the agent finish
its work and stops. It also stops when the agent itself leaves the meeting, on Ctrl+C or SIGTERM,
and when the harness stops for good, which is an error (exit code 1). It then stops the harness:
it closes its input, then sends SIGTERM and at last SIGKILL to its process group.

**When the harness fails.** If the harness stops, or a prompt fails (for example `Internal error`
or `Kiro failed to generate a response` from the model service), the runner starts the harness
again and logs `starting it again`. It tells the agent that it was restarted, so the agent reads
the state of its documents, such as the minutes, before it changes them. It delivers again what
the failed prompt carried; nothing is lost. It does this at most three times within ten minutes.
A harness that fails before the agent has ended its first turn is a setup error, such as a missing
login: the runner does not start it again and ends with an error.

**What the agent may do.** The harness asks the runner before it uses a tool. By default the
runner allows the office tools and rejects everything else, for example shell commands or edits
of files. To allow more, give patterns of tool titles with `--allow` (`*` is any text). The
patterns replace the default, so include the office tools, for example
`--allow '*office*' --allow 'read*'`. `--allow '*'` allows everything. A harness that does not
ask, because its own settings allow a tool, follows its own settings.

More exactly, the runner offers the harness no file system and no terminal of its own. By default it
allows the call of an office tool, such as `mcp__office__utterance_say`, unless its kind is
`execute`, `edit`, `delete` or `move`, and rejects every other call. It always allows the harness
to read the skills that it hands to it, in `.agent/skills` of the working directory, and nothing
outside that folder. With `--allow` it allows exactly the calls whose title matches one of the
patterns; case does not matter. Configure the
harness itself for what it may do without asking.

`--cwd DIR` sets the folder of the agent's session; the default is the current folder.

**Where the harness runs.** The runner starts the harness in a sandbox by default. It needs the
program `nono` in one version, and a harness with a model that the runner does not know needs its
host named. See [Run an agent in a sandbox](run-in-a-sandbox.md).

## See also

- [Give each agent a role](roles.md)
- [When the runner wakes the agent](../../explanation/when-the-runner-wakes-the-agent.md)
- [What the agent receives](../../explanation/what-the-agent-receives.md)
