# Run an agent once, without a meeting

Some agents do not belong in a meeting. A curator, for example, reads the released sources and
writes and checks wiki pages. Start such an agent on purpose: by hand, from a cron job or in CI.
Give it a task instead of a session:

```bash
office agent run --team-agent curator --confirm 3f9a1c0b2d4e \
  --task "Ingest the queue" -- opencode acp
office agent run --role-file curator.md --task-file task.md -- opencode acp
```

The runner starts the harness, hands it the office tools and the skills, and sends one prompt with
the role and the task. Then it waits for the end of the turn and stops the harness. It joins no
session, and nobody can answer the agent: it must decide by itself and say in its last message
what it did. The reply is in the log of the runner on stderr.

- The exit code is 0 when the turn ended well. It is 1 when the turn failed, the harness stopped
  or you interrupted the run. The runner does not start a failed harness again. A cron job or CI
  starts the run again, so write the task so that a second run does no harm.
- `--task` and `--session` exclude each other. `--wake` and `--decide-*` mean nothing without a
  session: the runner refuses them with a task. A configuration file may keep them for the
  meetings of the same agent.
- A team agent works as in a meeting: its role and tools come from its definition, you confirm
  the version, and what it writes names the agent, you as its agent launcher and the version.
  `--allow`, `--cwd` and the other options work as before.
- The tools for documents, tasks and notes need no session. A tool that needs one, such as
  `utterance_say`, takes it as an argument and fails without it.

## See also

- [The three roles around the wiki](../../explanation/three-roles-around-the-wiki.md): what a curator does
- [Agent templates in the reference](../../reference/agent-templates.md)
