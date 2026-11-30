# Settings in files

You can keep settings in two YAML files instead of flags and variables: your **user file**,
`config.yaml` in `$CFG/client` next to your key, for what holds for all your projects; and the
**project file**, `.office/config.yaml` in the folder where you start the commands, for what
belongs to the project, which you can check in. Each source overrides the one before it, key by
key: the defaults, the user file, the project file, the environment variables, the flags.

- The files never hold a secret. A key is the path of a key file, never the key itself.
- The files are strict. A typo stops the command with exit code 2 and names the file, the line and
  the key, for example `configuration file /work/.office/config.yaml, line 4: unknown key
  agent.wake.api-key`.
- A relative path in the project file is relative to the folder where you start the command; in
  the user file, relative to `$CFG/client`.
- `office config show` prints what the client will use and where each value comes from.

`office help config` lists all flags, variables, keys and rules. The options of the agent runner
are in the section `agent` of the same files (see
[Start an agent with a configuration file](../agents/configuration-file.md)).
