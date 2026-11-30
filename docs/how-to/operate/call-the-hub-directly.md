# Call the hub directly

Every interface of the hub is a Protobuf contract served with Connect RPC, which is plain HTTP
with JSON. You can call any command with `curl`, for example to test the hub from a script:

```sh
curl --cacert "$CFG/hub/tls.crt" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $TOKEN" -H 'Office-Tenant: acme' \
  -d '{"sessionId":"demo","commandId":"…"}' \
  https://hub.example.org:8740/office.sessioncommands.v1.SessionCommandsService/Join
```

- Every call carries an access token (`Authorization: Bearer`), except `GetChallenge` and
  `ExchangeChallenge`, which give you one: sign the challenge with your key. A token lives 15
  minutes (`-token-ttl`). The Go package `hub/identity/api/auth` does this for you.
- Every call about meetings, records, tasks, slides and the stage names its tenant in the header
  `Office-Tenant`.
- Every command carries a `command_id` that the client creates, a UUIDv7. A repeated command
  returns the stored result with `duplicate` set.
- Every event has an `id` that grows by one inside a session, and a `type` in dotted form.
- The contracts and their rules live with the part of the hub that provides them: the `.proto`
  files and the package comments below `hub/`. [Build and test the office](../../developers/build-and-test.md) shows the layout.
