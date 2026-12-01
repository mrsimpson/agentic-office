#!/bin/bash
# Starts the curator of the tenant once, with a task file. Run it with YOUR key (a human member must start
# a team agent). The harness is Claude Code through its ACP adapter; the model comes from the environment.
# Usage: run-curator.sh <task-file> [model]      example: run-curator.sh task-import.md claude-fable-5-2
set -euo pipefail
task="${1:?task file}"; model="${2:-claude-fable-5-2}"
tenant="${OFFICE_TENANT:-claude-web-office}"
version="$(office team-agent list --tenant "$tenant" --json | jq -r '.agents[]? | select(.id=="curator") | .version // empty')"
cd "$(mktemp -d)"
ANTHROPIC_MODEL="$model" office agent run --team-agent curator ${version:+--confirm "$version"} \
  --tenant "$tenant" --task-file "$task" -- npx -y @agentclientprotocol/claude-agent-acp
