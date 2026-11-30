# Let an agent run the office for you

The fastest way to use the office is to make an agent your front office. Give your agent the skill
that we ship. It then operates the `office` command line for you, so you do not need to learn the
commands first.

## Steps

1. Install the skill where your agent finds skills, for example in your coding agent (Claude Code,
   opencode or Kiro):

   ```sh
   npx skills add mrsimpson/agentic-office --skill office-assistant
   ```

2. Tell your agent what you want. The first time, say:

   > Set up the agentic office for me.

3. Answer its questions. It asks for the address of the hub, your tenant, your name, the language
   you speak and the agents that should join. It does not guess.
4. Do the few things that only you can do. You compare and confirm the fingerprint of the hub
   certificate. You allow the install of software. If you speak into the meeting, you start the
   microphone command in your own terminal.

After that, ask for what you need, in plain words:

- "Join the meeting `weekly` and keep the minutes."
- "Create a note taker, an archivist and a curator for our tenant from the templates."
- "Start the curator and ingest the released meetings into the wiki."
- "Why was my push refused?"

## What the agent does, and what it does not

The skill gives the agent rules, and you can rely on them:

- It reads `office help` instead of guessing commands, and it checks the result after each step.
- It never prints, sends or checks in a private key.
- It asks you before it installs software, changes a hub or writes outside your project.
- It never confirms a certificate fingerprint for you.
- It does not speak for you in a meeting.
- Before it changes anything, it looks at which hub and tenant it works in, and asks if they do
  not fit your task.

## Read more

- What the skill says: [`skills/office-assistant/SKILL.md`](../../skills/office-assistant/SKILL.md).
- The setup procedure that the agent follows:
  [the setup guide for agents](https://mrsimpson.github.io/agentic-office/agent-setup.md).
- Do it yourself: the [how-to guides](index.md) and the
  [tutorial](../tutorials/first-meeting-on-one-computer.md).
- What the ready-made agents do: [Agent templates](../explanation/agent-templates.md).
