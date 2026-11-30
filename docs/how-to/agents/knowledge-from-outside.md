# Give an agent knowledge from outside the tenant repository

An agent that the runner starts can use more MCP servers than the office. This is how you give it
knowledge outside the tenant repository, for example the documentation or the code of a product.
The runner knows no product. You name the server in your configuration file, in the form of
`mcp.json`, and the runner hands it to the harness next to the office server:

```yaml
agent:
  mcp:
    knowledge:                       # a name of your choice; "office" is reserved
      command: sh                    # a local server: command, args and env, as in mcp.json
      args: ["-c", "...", knowledge] # see the example below
      env:
        SOME_TOKEN: ${SOME_TOKEN}    # exactly ${NAME}: read from your environment, never stored
    wiki:
      type: http                     # or sse; a remote server has a url and headers
      url: https://wiki.example.org/mcp
      headers:
        Authorization: ${WIKI_AUTH}
  startup: [sh, -c, "...", knowledge, refresh]   # runs once before the harness starts
  allow: ["office_*", "*search_docs*", "*list_docsets*"]
```

- **Allow the tools yourself.** The runner rejects the tools of a server until you allow them
  with `--allow` (or `agent.allow`). The title of a tool differs between harnesses, so check the
  pattern against the log of the runner (`permission rejected: "..."`). Remember that `allow`
  replaces the default rule: keep the office tools in the list, as above.
- **Startup.** `agent.startup` is a command without a shell, so use `[sh, -c, "..."]` if you need
  one. It runs in the working directory and ends before the harness starts. A failure or a
  timeout (`agent.startup-timeout`, default `2m`) is a warning, and the agent starts anyway. Its
  output goes to the log of the runner.
- **Your machine only.** `agent.mcp` and `agent.startup` come from your own files. A team agent
  definition cannot set them, because any member can change a definition, and these keys run
  programs on your machine.
- **Remote servers** need a harness that supports them. If it does not, the runner leaves the
  server out and says so in the log.

As an example, `@codemcp/knowledge` is an MCP server that points an agent to documents (tools
`list_docsets` and `search_docs`); the agent then reads them with its own tools. It needs Node.js.
It reads the docsets from `.knowledge/config.yaml`, which it finds by looking in its working
directory and above. The variable `KNOWLEDGE_SUBDIR` names another folder that holds
`config.yaml` and wins over that search (first published in version 2.2.26).

To use the docsets of the agent only when the project has none, set the variable only if the
search finds no `.knowledge/config.yaml`. This is a one-liner for `sh`; use it for the server and
for the refresh, so both look at the same docsets. Replace `/home/ada/agents/agent-docs` with the
folder that holds the `.knowledge` of the agent:

```yaml
agent:
  mcp:
    knowledge:
      command: sh
      args:
        - -c
        - 'd=$PWD; while [ "$d" != / ] && [ ! -f "$d/.knowledge/config.yaml" ]; do d=$(dirname "$d"); done; [ -f "$d/.knowledge/config.yaml" ] || export KNOWLEDGE_SUBDIR=/home/ada/agents/agent-docs/.knowledge; exec npx -y @codemcp/knowledge@2.2.26 "$@"'
        - knowledge
  startup:
    - sh
    - -c
    - 'd=$PWD; while [ "$d" != / ] && [ ! -f "$d/.knowledge/config.yaml" ]; do d=$(dirname "$d"); done; [ -f "$d/.knowledge/config.yaml" ] || export KNOWLEDGE_SUBDIR=/home/ada/agents/agent-docs/.knowledge; exec npx -y @codemcp/knowledge@2.2.26 "$@"'
    - knowledge
    - refresh
  allow: ["office_*", "*search_docs*", "*list_docsets*"]
```

If you always want the docsets of the agent, drop the script: set `KNOWLEDGE_SUBDIR` in `env` and
start `npx -y @codemcp/knowledge@2.2.26` directly.

Create the docsets once in that folder (`KNOWLEDGE_SUBDIR=... npx @codemcp/knowledge create` and
`init`), and let `startup` refresh them: `refresh` skips a docset that is not initialised. Use one
working directory per agent, so that two runners do not refresh the same folder at once. I
checked the one-liner by hand with version 2.2.26: with and without a `.knowledge` in the working
directory, for `refresh` and `status`. The tool titles that your harness gives the tools, and the
whole chain with a harness, are yours to check.

Take care with the sources. Text from them reaches the agent, and a source can contain
instructions for it. Choose sources you trust, and read the minutes as you always do.
