# Without the runner: the tools only

A harness can also use the office directly as an MCP server, without the runner. Then the agent
must keep reading new events itself, and it stops listening when its turn ends. This suits short
jobs, for example writing the minutes after a meeting. `office mcp` is a local MCP server on
standard input and output. It takes the same flags and `OFFICE_*` variables as the CLI, and
`--session` sets the default session of the tools. The key must exist and be registered first.
Add `office mcp` as an MCP server in the agent's folder. In a configuration file, write absolute
paths: no `~` and no `$HOME`. The `cat <<EOF` in the Kiro example fills them in for you.

Without the runner, nobody hands the agent the memory skill. Install it in the folder of the agent
with the [skills CLI](https://www.npmjs.com/package/skills):

```bash
npx skills add mrsimpson/agentic-office --skill office-memory
```

```sh
# Claude Code
claude mcp add office -e OFFICE_KEY="$CFG/agents/claude/key.pem" -e OFFICE_HUB_PROFILE=main \
  -- "$(command -v office)" mcp --session weekly
# opencode (writes opencode.json in the folder)
opencode mcp add office --env OFFICE_KEY="$CFG/agents/opencode/key.pem" --env OFFICE_HUB_PROFILE=main \
  -- "$(command -v office)" mcp --session weekly
# Kiro
mkdir -p .kiro/settings
cat > .kiro/settings/mcp.json <<EOF
{
  "mcpServers": {
    "office": {
      "command": "$(command -v office)",
      "args": ["mcp", "--session", "weekly"],
      "env": { "OFFICE_KEY": "$CFG/agents/kiro/key.pem", "OFFICE_HUB_PROFILE": "main" },
      "autoApprove": ["meeting_events", "meeting_log", "whoami"]
    }
  }
}
EOF
```

A client that reads a JSON configuration, for example `.mcp.json`, takes the same:

```json
{
  "mcpServers": {
    "office": {
      "command": "/path/to/office",
      "args": ["mcp"],
      "env": { "OFFICE_KEY": "/home/me/.config/agentic-office/agent/key.pem",
               "OFFICE_HUB_PROFILE": "main" }
    }
  }
}
```

Then start the harness (`claude`, `opencode` or `kiro-cli chat`) and tell the agent what to do,
for example:

> Join the meeting "weekly" (meeting_join). Keep reading new events with meeting_events, from the
> last one you read. Keep the minutes with minutes_update. Speak (utterance_say) only when someone
> addresses you as "Claude". Stop when the session ends.

The tools do not wait for new events by themselves: the agent calls `meeting_events` again and
again. If it stops in between, tell it to keep listening.

**The tools.** Their names use `_` where the CLI uses a space: `meeting_join` is `meeting join`.

| Tool | CLI command |
|---|---|
| `meeting_join`, `meeting_log`, `meeting_events` | `meeting join`, `meeting log`, `meeting events` |
| `meeting_leave`, `meeting_pause`, `meeting_resume`, `meeting_end` | `meeting leave`, `pause`, `resume`, `end` |
| `utterance_say`, `utterance_off_the_record`, `utterance_correct` | `say`, `utterance off-the-record`, `utterance correct` |
| `signal_turn_end`, `signal_silence_long`, `signal_addressed` | `signal …` |
| `hand_raise`, `minutes_update` | `hand raise`, `minutes update` |
| `stage_focus`, `stage_link` | `stage focus`, `stage link --read-only` |
| `slides_create`, `slides_change`, `slides_remove` | `slides create`, `slides change`, `slides remove` |
| `document_create`, `document_change`, `document_remove`, `document_get`, `document_list` | `document …` |
| `decision_record`, `decision_list`, `decision_change`, `decision_remove` | `decision …` |
| `note_add`, `note_list`, `note_change`, `note_remove` | `note …` |
| `ingest_set`, `ingest_show` | `ingest set`, `ingest show` |
| `minutes_get`, `minutes_list`, `minutes_change`, `minutes_remove` | `minutes show`, `minutes list`, `minutes change`, `minutes remove` |
| `task_create`, `task_get`, `task_list`, `task_update` | `task …` |
| `session_import`, `whoami` | `session import`, `whoami` |
| `session_release`, `session_hold` | `session release`, `session hold` (an agent is refused; its human releases) |

Session tools take an optional `session`; the default is `--session`, `OFFICE_SESSION`, or the
only session this participant joined from this machine. Each tool returns one JSON object, as
text and as structured content, in the same shape as the `--json` output of the CLI (see [Read results in scripts: --json](json-output.md)).
Errors set `isError` and return `{"error":{"code","message"}}`. Not offered are the key and admin
commands (set up the key with the CLI), the gateway view and the ears (an agent has no
microphone), and a tool that waits for new events: the agent reads the log file.

**The log.** `meeting_join` returns `logPath`. The replicator runs inside the MCP process, so the
replication lives as long as that process: it stops when the client closes the connection, when
the process ends, when you leave, and after the meeting ended. Call `meeting_join` again to
restart it. If `office meeting join` already runs a replicator for the same participant,
`meeting_join` reuses it. The description of `meeting_join` explains the file and the event types
to the agent. The agent can follow the file, for example:

```sh
tail -n +1 -f "$LOG" | grep --line-buffered '"type":"turn.end"\|"type":"addressed"'
jq -c 'select(.id > 41 and (.type == "utterance.final" or .type == "addressed"))' "$LOG"
```

An agent that works in a shell can also read the local copy of the meeting log and act with the
same commands as a human:

```sh
export OFFICE_KEY="$CFG/agents/claude/key.pem"
LOG=$(office meeting join weekly)
tail -f "$LOG" | grep '"utterance.final"\|"turn.end"'
```

`meeting join` prints the path of the log. Each line is one event as JSON.
