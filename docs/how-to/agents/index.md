# Bring in an agent

An agent is a participant like you. It follows the meeting and acts through tools: it can keep
the minutes, record decisions, raise its hand, write documents, show slides and speak. Several agents can take
part in the same meeting, for example Claude Code, opencode and Kiro next to each other. The
**agent runner** (`office agent run`) keeps each one in the meeting, so that people can talk to
it in plain words. Each agent needs:

- its **own participant ID and key**, so that everyone sees who said or recorded what;
- its **own folder**, where its tool keeps its work and settings;
- the **hub and its certificate**, as for a human (see [Set up once](../participate/set-up-once.md)). On the
  computer of a human participant, the agent uses the same hub profile.

## The steps

1. [Create and register the keys](keys.md)
2. [Start the agent with the runner](start-with-the-runner.md)
3. [Run the agent in a sandbox](run-in-a-sandbox.md): install nono, name the hosts and folders
4. [Give each agent a role](roles.md)
5. [Share an agent with the team](share-with-the-team.md), also from a template
6. [Run an agent once, without a meeting](run-once.md), for example a curator
7. [Teach the agent the memory of the team](memory-of-the-team.md)

## Tune and extend

- [Bring a decision model](decision-model.md) and [a forwarding judge](forwarding-judge.md)
- [Start an agent with a configuration file](configuration-file.md)
- [Give an agent knowledge from outside the tenant repository](knowledge-from-outside.md)
- [Without the runner: the tools only](tools-only.md)
- [Read results in scripts: `--json`](json-output.md)
- [Run an agent in a container](in-a-container.md)

## Background

- [When the runner wakes the agent](../../explanation/when-the-runner-wakes-the-agent.md)
- [What the agent receives](../../explanation/what-the-agent-receives.md)
- [What the sandbox protects](../../explanation/what-the-sandbox-protects.md)
- [Agent templates](../../explanation/agent-templates.md) and
  [the three roles around the wiki](../../explanation/three-roles-around-the-wiki.md)
