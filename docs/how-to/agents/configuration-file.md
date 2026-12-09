# Start an agent with a configuration file

The commands in [Start the agent with the runner](start-with-the-runner.md) are long. Put the options into a file instead, and start the agent with
`office agent run` alone. The file is YAML. There are two places for it:

- your **user file**, `config.yaml` in your configuration folder, next to your key:
  `$XDG_CONFIG_HOME/agentic-office/client/config.yaml` if you set that variable, else
  `~/.config/agentic-office/client/config.yaml` on Linux and
  `~/Library/Application Support/agentic-office/client/config.yaml` on a Mac. Use it for what
  holds for all your projects, for example your decision model;
- the **project file**, `.office/config.yaml` in the folder where you start the command. Use it
  for what belongs to the project, for example the role of the agent.

The project file wins over the user file, key by key. Environment variables win over both
files, and the options on the command line win over everything. So you can still change one
thing for one start, for example `office agent run --wake turn-end`.

Keep one folder per role in the project, each with its own `.office/config.yaml`, and check the
files in with the project. For example, `agents/minutes/.office/config.yaml`:

```yaml
agent:
  session: weekly
  harness: [npx, -y, "@agentclientprotocol/claude-agent-acp"]
  role-file: minutes.md            # next to the folder .office, that is agents/minutes/minutes.md
  wake:
    strategy: decision-model
    url: https://api.typesafe.ai/v1/systemone
    model: jev-1.14.0
    key-env: OFFICE_DECIDE_KEY     # the name of the variable with the key, never the key
```

Then:

```sh
cd agents/minutes
export OFFICE_DECIDE_KEY=...      # your key stays in the environment
OFFICE_KEY="$CFG/agents/claude/key.pem" office agent run
```

**Keys never go into a file.** The file only names the environment variable that holds the key
(`key-env`). So nobody finds a key in the repository. If two models need two keys, give them two
variables, for example `key-env: TYPESAFE_KEY` in one file and `key-env: CLOUDFLARE_KEY` in the
other.

The sandbox has its own keys, `agent.sandbox` and `agent.sandbox-hosts`, `agent.sandbox-allow` and
`agent.sandbox-read` (see [Run an agent in a sandbox](run-in-a-sandbox.md)). Put them in your user
file or give them as flags. The harness cannot change either, and it cannot change the project
file on a Mac; on Linux it can (see the same page).

Two keys are rarely needed: `agent.wake.timeout` (`--decide-timeout`, default `10s`) and
`agent.token-check` (`--token-check`, default `20s`). The second one sets how often the runner of a
team agent renews the token of the agent. It has no effect for a personal agent. Usually there is no
reason to change it.

A typo stops the command and names the file, the line and the key, for example
`line 6: unknown key agent.wake.modell`. To see what the runner will use and where each value
comes from, run `office config show` in the same folder. It shows whether the key variable is
set, but never the key. `office help config` lists all keys.

Relative paths in the project file, such as `role-file`, are relative to the folder where you
start the command. A flag that changes the wake strategy, for example `--wake turn-end`, leaves out
the `wake` settings of the files that do not fit it. Keys that exclude each other are `role` and
`role-file`, and `wake.command` and `wake.url`: when a higher source sets one, the other one from a
lower source no longer counts.
