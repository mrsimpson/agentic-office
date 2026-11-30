# Teach the agent the memory of the team

The office ships a skill, `office-memory`, that tells an agent how to read and write the memory of
the team: which artifacts never change (minutes, decisions and notes), how to write a page of the
wiki with its front matter, and how to bring a meeting into the wiki.

With the runner, you do not install it. Before the runner starts the harness, it writes the skill
into the folder of the agent (`--cwd`), and the harness offers it to the agent:

- `.agent/skills/office-memory/`: Kiro and opencode read skills from there.
- `.claude/skills/office-memory`: a link to the same folder, for Claude Code.

The runner writes the skill of its own release at every start and replaces its earlier copy. It
never replaces a folder `office-memory` that it did not write, for example one that you installed
yourself: it keeps it and warns in its log. Remove that folder if the agent should get the skill
of the office.

If the folder of the agent is in a Git repository, the runner adds both paths to the file
`.git/info/exclude` of the repository, so you do not commit them by accident. It does not change
your `.gitignore`. Without Git, nothing needs to be done.

Do not change the skill. Put the rules of your team into the role of the agent instead.

## See also

- [The wiki of the team](../../explanation/the-wiki-of-the-team.md)
- [The three roles around the wiki](../../explanation/three-roles-around-the-wiki.md)
- [The methods behind the wiki](../../explanation/methods-behind-the-wiki.md)
