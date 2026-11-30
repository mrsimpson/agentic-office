# Read results in scripts: --json

With `--json` (or `OFFICE_JSON=1`), a command prints exactly one JSON object on one line on
standard output, also when it fails, so a script can pipe it to `jq`. The field names are
camelCase. An event has the same form as its line in the local log. On failure the object is
`{"error": {"code": "permission_denied", "message": "…"}}`: the code is the code of the hub or one
of `usage`, `no_key`, `no_session` and `error`. The exit code is 0 for success, 1 for an error and
2 for a wrong call. `office help json` has the details, and the help of each command names its
result.
