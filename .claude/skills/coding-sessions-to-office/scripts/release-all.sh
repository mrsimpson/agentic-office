#!/bin/bash
# Joins the imported sessions (ccr-*) of the tenant, ends them and releases what they staged.
# Run it with YOUR key (office), not with the key of claude-web (office-web).
# Needs: office, jq.
#
# Usage:
#   .claude/skills/coding-sessions-to-office/scripts/release-all.sh [--yes] [--no-release] [session ...]
#
#   --yes          do not ask before the first change
#   --no-release   only join and end the sessions; the hub then releases after the grace period
#                  (24 hours unless the tenant sets another one), and you can hold a session
#                  before with: office session hold <session>
#   session ...    only these sessions; without them, every running session that starts with ccr-,
#                  the oldest conversation first (by its original time)
#
# A release is final: the hub writes it into the Git history of the tenant with you as author.
# If the hub finds a quote that is off the record, the session ends, but it is not released.
# The script then prints the session, and you decide with: office session release <session>
set -uo pipefail

tenant="${OFFICE_TENANT:-claude-web-office}"
yes=0
release=1
sessions=()
for arg in "$@"; do
  case "$arg" in
    --yes) yes=1 ;;
    --no-release) release=0 ;;
    -*) echo "unknown flag: $arg" >&2; exit 2 ;;
    *) sessions+=("$arg") ;;
  esac
done

for tool in office jq; do
  command -v "$tool" >/dev/null || { echo "missing tool: $tool" >&2; exit 2; }
done

echo "You are: $(office whoami --tenant "$tenant" 2>&1 | tail -1) (tenant $tenant)"

if [ ${#sessions[@]} -eq 0 ]; then
  mapfile -t sessions < <(office session list --tenant "$tenant" --json \
    | jq -r '[.sessions[] | select(.sessionId | startswith("ccr-")) | select(.endedAt | not)]
             | sort_by(.originalStartedAt // .startedAt) | .[].sessionId')
fi
if [ ${#sessions[@]} -eq 0 ]; then
  echo "No sessions to process."
  exit 0
fi

echo "Sessions (${#sessions[@]}):"
printf '  %s\n' "${sessions[@]}"
if [ "$release" -eq 1 ]; then
  echo "Action: join, end and RELEASE (final)."
else
  echo "Action: join and end; the hub releases after the grace period."
fi
if [ "$yes" -ne 1 ]; then
  read -r -p "Continue? Type yes: " answer
  [ "$answer" = "yes" ] || { echo "Stopped."; exit 1; }
fi

ok=()
held=()
failed=()
for s in "${sessions[@]}"; do
  printf '%s: ' "$s"
  if ! office meeting join "$s" --tenant "$tenant" --no-browser >/dev/null 2>&1; then
    echo "join failed"; failed+=("$s"); continue
  fi
  args=(meeting end --session "$s" --tenant "$tenant" --json)
  [ "$release" -eq 1 ] && args+=(--release)
  if out=$(office "${args[@]}" 2>&1); then
    echo "done"; ok+=("$s")
  elif printf '%s' "$out" | grep -qi "off the record\|quote"; then
    echo "ended, NOT released (quote off the record)"; held+=("$s")
  else
    echo "end failed: $(printf '%s' "$out" | tail -1)"; failed+=("$s")
  fi
done

echo
echo "Done: ${#ok[@]}   Not released (quotes): ${#held[@]}   Failed: ${#failed[@]}"
[ ${#held[@]} -gt 0 ] && printf 'Check and release by hand:\n  office session release %s\n' "${held[@]}"
[ ${#failed[@]} -gt 0 ] && printf 'Failed:\n  %s\n' "${failed[@]}"
exit $(( ${#failed[@]} > 0 ))
