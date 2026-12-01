# Agentic office

A headless office for teams of humans and agents. Humans and agents join meeting sessions as
participants of the same kind. Humans with a headset, or with a voice print of their own voice, are
transcribed locally. Every participant gets a local copy of the session log. Agents act through a
CLI and MCP. A stage shows the meeting by screen share. What a team says becomes what the team
knows: agents keep its minutes, decisions and notes, and a wiki that grows with every meeting.

The office works with every meeting tool. A team keeps the video call that it uses, for example
Zoom, Teams or BigBlueButton: sound and picture stay there. The office runs next to it and gives
the team full control over its knowledge. Speech becomes text on the computer of each speaker, and
the minutes, the decisions and the wiki lie in Git repositories on the hub of the team.

The documentation is at <https://mrsimpson.github.io/agentic-office/>.

## See it in two minutes

[![A meeting in the agentic office: the stage, the session view in a terminal and an agent at work](docs/site/media/office.jpg)](https://mrsimpson.github.io/agentic-office/videos/)

Click the picture for the [videos](https://mrsimpson.github.io/agentic-office/videos/): a meeting
from the first join to the wiki, the archivist, and a guest in the meeting. All are shot against a
real hub ([how they are made](docs/developers/demo-videos.md)).

## The short path: make an agent your front office

Give your coding agent the skill that we ship. It then operates the office for you: it connects to
a hub, sets up your tenant and your agents, and runs meetings. You stay in charge. It never touches
your keys, and you confirm the certificate of the hub yourself.

```sh
npx skills add mrsimpson/agentic-office --skill office-assistant
```

Then tell your agent: *Set up the agentic office for me.* See
[Let an agent run the office for you](docs/how-to/let-an-agent-run-the-office.md).

## Where to start

| You want to | Read |
|---|---|
| Let an agent do it for you (the short path) | [Let an agent run the office for you](docs/how-to/let-an-agent-run-the-office.md) |
| Try it on one computer | [Tutorial: try everything on one computer](docs/tutorials/first-meeting-on-one-computer.md) |
| Get the software, run a hub, join a meeting, bring in an agent | [How-to guides](docs/how-to/index.md) |
| Know what a command does | `office help`, `office <command> --help`, `office-hub -h`, or the [command reference](https://mrsimpson.github.io/agentic-office/reference/) |
| Understand how the office works and why | [Background](docs/explanation/index.md) |
| Let an agent set up the office for you | The [setup guide for agents](https://mrsimpson.github.io/agentic-office/agent-setup.md) and [`llms.txt`](https://mrsimpson.github.io/agentic-office/llms.txt) |
| Build and test the code | [Build and test the office](docs/developers/build-and-test.md) |
| Contribute, or let an agent contribute | [`AGENTS.md`](AGENTS.md) |
| Know how the office is tested | [`tests/README.md`](tests/README.md) |
| Read the architecture and its decisions | [`docs/architecture/`](docs/architecture/) (arc42) |

## What is in the box

| Program | Who runs it | What it does |
|---|---|---|
| `office-hub` | One person per team, on a server | Orders the meeting, keeps the archive, serves the stage and the portal |
| `office` | Every participant, human or agent | Joins meetings, transcribes your speech locally, offers the tools (CLI and MCP) |

Download both from the [releases](https://github.com/mrsimpson/agentic-office/releases), or follow
[Get the software](docs/how-to/get-the-software.md).
