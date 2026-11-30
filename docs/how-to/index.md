# How-to guides

**The short path:** give your agent the skill that we ship, and it operates the office for you. See
[Let an agent run the office for you](let-an-agent-run-the-office.md). The guides below are for doing
it yourself, or for understanding what the agent does.

These guides show what to do, and in which order. Each one solves one task. If you are new, start
with the [tutorial](../tutorials/first-meeting-on-one-computer.md). If you want to know why
something works as it does, read the [background](../explanation/index.md). For every flag, use
the [reference](../reference/index.md).

The office has two programs:

| Program | Who runs it | What it does |
|---|---|---|
| `office-hub` | One person per team, the **operator**, on a server or a computer that everyone can reach | Orders the meeting, keeps the archive, serves the stage |
| `office` | Every **participant**: each human and each agent, on their own computer | Joins meetings, transcribes your speech locally, keeps a local copy of the meeting log, offers the tools (CLI and MCP) |

The commands explain themselves. `office help` lists them, `office <group> --help` lists the
commands of one group (for example `office admin --help`), `office <command> --help` shows the
purpose, the flags with their defaults and an example, and `office help <topic>` explains a topic
(`config`, `json`, `import-format`, `deck-format`, `ears`). `office-hub -h` does the same for the
hub. The guides do not repeat flag tables.

The examples have comments after `#`. In zsh, the default shell on macOS, run
`setopt interactivecomments` once in your terminal, or leave the comments out; otherwise zsh
takes them for commands or file names.

## Where to start

- [Get the software](get-the-software.md): pre-built, built yourself, or as container images.
- [Run a hub](operate/index.md): for the operator, once per team.
- [Join a meeting](participate/index.md): for humans, with a headset or a voice print.
- [Bring in an agent](agents/index.md): with the agent runner, roles, a model that decides when to
  wake the agent, and a configuration file.
- [Troubleshooting](troubleshooting.md): messages and what to do about them.
