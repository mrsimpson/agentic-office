# Deployment View

## Deployment overview

The first stage has one environment. It contains one office hub, the computers of the human
participants and the runtimes of the agents. An agent and its participant client must share a
file system. The CLI and the log replicator run on both client nodes. The diagram shows them only
once (see the `hosts` of each node). OPEN: is the hub self-hosted or in the cloud?

```arc42
:::diagram
id: deployment-overview
view: deployment
notation: mermaid-architecture
:::
```

```mermaid
architecture-beta
    group env-mvp(cloud)[First stage]
    group dn-participant-laptop(server)[Participant computer] in env-mvp
    group dn-agent-runtime(server)[Agent runtime] in env-mvp
    group dn-office-hub(server)[Office hub] in env-mvp
    service bb-ears(disk)[Ears] in dn-participant-laptop
    service bb-cli(server)[office CLI] in dn-participant-laptop
    service bb-replicator(disk)[Log replicator] in dn-participant-laptop
    service bb-mcp(server)[MCP server] in dn-agent-runtime
    service bb-agent-runner(server)[Agent runner] in dn-agent-runtime
    service bb-session-service(server)[Meeting session] in dn-office-hub
    service bb-records(database)[Records] in dn-office-hub
    service bb-tasks(database)[Tasks] in dn-office-hub
    service bb-slides(database)[Slides] in dn-office-hub
    service bb-documents(database)[Documents] in dn-office-hub
    service bb-stage(internet)[Stage] in dn-office-hub
    service bb-portal(internet)[Portal] in dn-office-hub
    service bb-identity(server)[Identity] in dn-office-hub
    service bb-archive(disk)[Archive] in dn-office-hub
    service bb-tenants(database)[Tenants] in dn-office-hub
    service bb-wiki(database)[Wiki] in dn-office-hub
    bb-ears:R --> L:bb-session-service
    bb-replicator:R --> L:bb-session-service
    bb-mcp:L --> R:bb-session-service
```

## First stage

The environment in which the system first runs in our own team.

```arc42
:::deployment-node
id: env-mvp
title: First stage
type: environment
:::
```

## Participant computer

The laptop of a human with a headset or with a voice print. It runs the CLI, the log replicator and the ears with local
Whisper. On request it also runs the voice, which hands text to a speech program of the computer. The client comes as a ready binary for Linux and macOS. It chooses its speech model by
the spoken language and by whether its build can use a GPU, downloads it once, on first use, and
checks it (`dec-model-download`). It replaces its own binary by a newer release on request, after it has
checked the signature of the release (`dec-client-update`). OPEN: minimum hardware for real-time Whisper with the large
models.

```arc42
:::deployment-node
id: dn-participant-laptop
title: Participant computer
type: device
parent: env-mvp
hosts: bb-cli, bb-client-core, bb-replicator, bb-sync, bb-updater, bb-ears, bb-voice, bb-skills
:::
```

## Agent runtime

The computer or container in which the agent runs, for example Claude Code on a laptop or in a
cloud session. It runs the MCP server, the CLI and the log replicator in the same file system as
the agent. With the agent runner, the runner starts the agent harness as its child process on this
node, and the harness starts the MCP server. The runner hands the harness the office memory skill
on this node. A forwarding judge or a decision model that the
user
brings runs wherever the user puts it: as a command on this node, or behind an endpoint that the
node can reach.

```arc42
:::deployment-node
id: dn-agent-runtime
title: Agent runtime
type: container
parent: env-mvp
hosts: bb-mcp, bb-cli, bb-client-core, bb-replicator, bb-sync, bb-agent-runner, bb-skills
:::
```

## Office hub

One server or container that runs the hub: the meeting session, the records, the tasks, the
slides, the wiki, the stage, the portal and the archive. The archive stores sessions, decisions, minutes, notes, tasks
and slide decks in a local Git repository on this host (`dec-yaml-git-storage`); the push to a remote
is mocked. The host needs the Git command line tool. The hub also serves the repository of every tenant over
the Git protocol (`dec-artifact-sync`). It keeps the participants and their keys (identity)
permanently. The operator gives the hub its signing key for the tree heads (`dec-merkle-log`) at
every start, at first as a key file on the command line, and creates that key with a separate
command of the hub. The hub does not create a signing key by itself and does not start without
one (`dec-hub-signing-key`).

```arc42
:::deployment-node
id: dn-office-hub
title: Office hub
type: server
parent: env-mvp
hosts: bb-session-service, bb-records, bb-tasks, bb-slides, bb-documents, bb-stage, bb-portal, bb-identity, bb-tenants, bb-archive, bb-git-access, bb-artifacts, bb-wiki
:::
```

## Documentation site

The documentation of the office is one site on GitHub Pages: the user guide, the command
reference, the pages for developers and, as a section, the architecture (`dec-docsite`). It also
serves an index and a short setup guide for agents. The review sites of pull requests are
published beside it. The site hosts no building block of the office.

```arc42
:::ignore H012 the documentation site hosts no building block of the office; it is documentation tooling (dec-docsite)
:::
:::deployment-node
id: dn-docsite
title: Documentation site
type: server
parent: env-mvp
:::
```
