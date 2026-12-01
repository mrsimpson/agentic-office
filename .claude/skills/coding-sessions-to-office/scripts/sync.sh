#!/bin/bash
# Stop hook: sends the transcript of this Claude Code session to the office as an imported
# session. The first run creates the session, later runs extend it. Never blocks the session.
dir="$(cd "$(dirname "$0")" && pwd)"
input="$(cat)"
transcript="$(printf '%s' "$input" | jq -r '.transcript_path // empty')"
sid="$(printf '%s' "$input" | jq -r '.session_id // empty')"
[ -n "$transcript" ] && [ -f "$transcript" ] && [ -n "$sid" ] || exit 0
command -v office-web >/dev/null || exit 0
tmp="$(mktemp)"; trap 'rm -f "$tmp"' EXIT
python3 -I "$dir/cc2office.py" "$transcript" > "$tmp" || exit 0
office-web session import "$tmp" --session "cc-${sid%%-*}" >>"${TMPDIR:-/tmp}/coding-sessions.log" 2>&1 || true
exit 0
