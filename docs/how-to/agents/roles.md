# Give each agent a role

The role tells the agent what to do in the meeting. Write it in plain words, with `--role TEXT`
or in a file with `--role-file FILE`. Give each agent its own role, so that they do not talk over
each other. For example:

- `minutes.md`, for Claude Code:
  > You are Claude, the minute taker. Keep the minutes with minutes_update after each topic.
  > Answer when someone asks you about what was said or decided. Otherwise stay silent.
- `tasks.md`, for opencode:
  > You are opencode, the task keeper. When someone takes on a piece of work, create a task with
  > task_create, with the person as the assignee. Speak only when someone asks you about tasks.
- `decisions.md`, for Kiro:
  > You are Kiro, the decision keeper. Record each decision with decision_record, in one clear
  > sentence. Speak only when someone asks you about decisions.

All three can run in the meeting `weekly` at the same time. Each agent hears the others: the
runner also tells it what the other agents said, and that they are agents.

## See also

- [Share an agent with the team](share-with-the-team.md), also from a template
- [Agent templates](../../explanation/agent-templates.md): ready-made roles
