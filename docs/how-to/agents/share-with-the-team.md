# Share an agent with the team

A **team agent** belongs to a tenant, not to a person. It has no key of its own, so there is
no key to copy around: every member of the tenant can start it, and it writes under its own name.
Use it for the agents that the whole team wants, for example the minute taker.

Three steps bring a team agent to your team:

1. A tenant admin creates the agent. The agent ID is a participant ID: it is unique in the whole
   hub, and it is never used again.

   ```bash
   office team-agent create minutes --name "Minutes keeper" --tenant acme
   office team-agent list --tenant acme       # every member can list them
   ```

2. Any member writes the definition: a YAML file at `agents/minutes.protected.yaml` in the clone of the
   tenant (see [Work on files in a local directory](../participate/local-files.md)), and
   pushes it with Git. The hub checks the file against the schema `office.agent.v1`, and Git
   keeps every version.

   ```yaml
   schema: office.agent.v1
   role: |
     You are the minute taker. Keep the minutes with minutes_update after each topic.
     Answer when someone asks what was decided. Otherwise stay silent.
   allow: [fetch]           # optional: tool titles to allow besides the office tools
   wake:                    # optional
     strategy: turn-end     # turn-end (default), llm or decision-model
   ```

   The file holds only what the team shares: the role, the extra tools and the wake strategy.
   Any other field is refused, so a definition cannot carry a command, a folder, an address or
   a key. These stay on your computer: the harness command, `--cwd`, and the model of a wake
   strategy (`--decide-cmd`, `--decide-url`, `--decide-model`).

3. Any member starts the agent. You become its **agent launcher**:

   ```bash
   office agent run --session weekly --team-agent minutes --tenant acme -- opencode acp
   ```

   The first time, and whenever the definition has changed since you confirmed it, the runner
   shows the definition (with the added tools first) and asks `Run it? [y/N]`. Read it: the
   role and the tools decide what the agent does with your files and tools. In a script, give the
   version that you confirm: `--confirm VERSION` (the runner prints it when it asks).

## Start from a template

Most teams need the same agents, so the hub ships them as templates. A tenant admin lists them
and assigns one when they create the agent:

```bash
office team-agent templates --tenant acme
office team-agent create notes --template note-taker --tenant acme
office team-agent create archive --template archivist --tenant acme
office team-agent create curator --template curator --tenant acme
```

The hub writes the definition as `agents/<agent>.protected.yaml` in the tenant, so you can skip step 2.
Without `--name`, the agent gets the display name of the template. From then on the file is
yours: members change it with Git, and a new release never changes it by itself. The first start asks for
your confirmation, as in step 3.

A new release can ship a better template. A tenant admin writes it again for an existing
agent, and can rename the agent in the same call:

```bash
office team-agent update curator --template curator --tenant acme
office team-agent update curator --name "Wiki curator" --tenant acme
```

The new text replaces the file, so changes that members made to it are gone from the file (Git
keeps them in the history). Every agent launcher confirms the new definition again, as in step 3.
At least one of `--template` and `--name` is required.

What the three templates do, and why, is in
[Agent templates](../../explanation/agent-templates.md) and
[The three roles around the wiki](../../explanation/three-roles-around-the-wiki.md). Start the
curator with a task, see [Run an agent once, without a meeting](run-once.md).

## What you can rely on

- **Your key stays yours.** The runner asks the hub for a token as the agent. The harness gets
  only that token, never your key.
- **You can see who runs what.** The stage, the portal and the terminal show the agent with
  you as its agent launcher: `Minutes keeper (agent launcher Ada)`. The join of the agent in the
  session log also names the version of the definition. The commits and records of the agent
  carry the version in the author name, for example
  `Minutes keeper (agent launcher Ada, definition 3f9a1c0b2d4e)`.
- **One agent launcher for each session.** If someone else already runs `minutes` in the
  session, your runner stops with "already joined". After that runner has left, you can start it.
  The same agent can run in other sessions at the same time.
- **No agent changes a definition.** A push of an agent that changes `agents/*.protected.yaml` is refused,
  so an agent cannot rewrite its own role or the role of another agent. Members change it, with
  their own keys.
- **Leaving ends it.** The token of the agent stops working at once when you leave the tenant,
  when your key is revoked, or when a tenant admin removes the agent
  (`office team-agent remove minutes`). The runner then stops by itself: it renews the token of the
  agent every 20 seconds, and when the hub refuses a new token for good, it ends. Usually there is
  no reason to change this interval (`--token-check` or `agent.token-check`, for example `5s`).

Any member can change a definition, and the change reaches everyone who starts the agent next.
That is why the runner asks again after a change. Read the question each time.

**Without a human, for example on a server.** A team agent can run with a key of its own. A tenant
admin registers it:

```bash
OFFICE_KEY=/srv/office/minutes.pem office key create         # on the server; prints the public key
office admin key add minutes "<public key>" --tenant acme    # a tenant admin
```

The server starts the agent with that key and names the version of the definition:

```bash
OFFICE_KEY=/srv/office/minutes.pem OFFICE_TENANT=acme \
  office agent run --session weekly --team-agent minutes --confirm 3f9a1c0b2d4e -- opencode acp
```

The agent joins with its own key and takes its role from the same definition. It has no agent
launcher, so what it writes names only the agent. Nobody can answer a question on a server, so the
runner starts only with the version that you name. After a change of the definition, the runner
refuses the old version: read the new one, then start it with the new version. A tenant admin who
revokes the key (`office admin key revoke`) ends the agent at once. Treat the key like any other
secret on the server: whoever can read it can start the agent.
