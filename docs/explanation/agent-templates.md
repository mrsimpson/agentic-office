# Agent templates

Nearly every team needs the same agents: one that takes notes in meetings, one that looks up what
the team already knows, and one that keeps the wiki in order. The hub ships them as **templates**,
so that nobody writes these roles from scratch.

## What a template is

A template is a definition of a [team agent](../how-to/agents/share-with-the-team.md), ready to
use. It is a short file with three fields:

| Field | What it holds |
|---|---|
| `role` | The text that tells the agent what it does |
| `allow` | The names of extra tools that the agent may use besides the tools of the office (optional) |
| `wake` | How the agent is woken in a meeting: at the end of each turn, or by a model (optional) |

The hub checks every definition against this schema, and a template as well. A definition holds
no command, no address, no credential and no model. Those belong to the person who runs the
agent: the harness, the model and the keys stay on that computer. So a template never decides
which model you pay for. If you want a cheaper model for a part of the work, your harness
chooses it: a role can only say that a cheap model is enough.

## The templates

| Template | What the agent does |
|---|---|
| `note-taker` | Captures a meeting: corrects transcription errors, keeps the minutes, records decisions, tasks and notes |
| `archivist` | Researches for a running meeting, only reads |
| `curator` | Keeps the wiki, outside a meeting, on one task |

[The three roles around the wiki](three-roles-around-the-wiki.md) explains how they work
together. The exact texts are in the
[reference](../reference/agent-templates.md).

## What happens when you assign one

A tenant admin creates a team agent with a template. The hub creates the agent and writes the
template as the definition of that agent in the repository of the tenant.

From then on the file is yours:

- Members of the tenant change it with Git, like every file of the tenant.
- A new release of the hub never changes it. The template and your agent are not linked. A
  tenant admin can write a newer template again on purpose (see below).
- When you start the agent, the runner shows you the definition and asks you to confirm it. It
  asks again after every change. Read it each time: the role and the tools decide what the agent
  does with your files.
- No agent can change a definition, so an agent cannot rewrite its own role.

If a new release ships a better template, a tenant admin renews the agent:

```bash
office team-agent update curator --template curator --tenant acme
```

The hub replaces `agents/curator.protected.yaml` with the current text of the template. Changes that
members made to the file are gone from it, but Git keeps them in the history. Every agent
launcher confirms the new definition again before the agent starts. `office team-agent templates
--json` shows the current texts.

## How the roles are written

The roles are short and in the imperative. They are divided into sections with a tag, for
example `<job>`, `<minutes>` or `<quality>`, so that the agent finds each rule again. A rule
that needs a reason gives it.

A role names a method instead of explaining it, for example "write atomic notes" or "link each
page to a map of content". Agents know these methods, and so a short name replaces a long
instruction. [The methods behind the wiki](methods-behind-the-wiki.md) lists the names and their
authors.

The agent runner gives the agent the rules of a meeting before the role. A role says only what is
different for this agent. The note taker, for example, does not ask back when a word is unclear,
because that would interrupt the meeting. It writes "unclear" instead.

## Why templates and not a default

- **No surprise.** An agent starts only when a person assigns it. The hub does not create agents
  for a new tenant.
- **Your text.** You can change a role to suit your team. A shared default could not follow
  everybody's changes.
- **The confirmation still protects you.** Because the file is part of your tenant, the runner
  can show you every change before an agent acts on it.

## Read more

- Do it: [Share an agent with the team](../how-to/agents/share-with-the-team.md).
- The technical view: [the architecture](../architecture/).
