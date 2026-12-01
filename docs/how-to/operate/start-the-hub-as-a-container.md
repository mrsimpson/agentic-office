# Start the hub as a container

Use this if you prefer containers to a binary. The other way is [Start the hub with the binary](start-the-hub.md).

With Docker or Podman (`podman` instead of `docker`):

```sh
H=ghcr.io/mrsimpson/agentic-office/office-hub
docker volume create office-hub
docker run --rm -v office-hub:/data $H keygen /data/signing.key
docker run -d --name office-hub --restart unless-stopped -p 8740:8740 -v office-hub:/data $H \
  -data-dir /data -addr 0.0.0.0:8740 -signing-key /data/signing.key \
  -first-system-admin root=<your public key> -tls-hosts hub.example.org -public-url https://hub.example.org:8740
docker cp office-hub:/data/tls.crt hub.crt
```

The last command copies the certificate; the participants usually do not need the file (see [Give the participants the fingerprint](give-the-fingerprint.md)). `--restart unless-stopped` starts
the hub again after a restart of the server. When you pass flags to the image, pass all of them,
as in the example (the default command is `-data-dir /data -addr 0.0.0.0:8740 -signing-key
/data/signing.key`).

**Health check.** For a container platform (Kubernetes, a load balancer), the hub answers
`GET /healthz` with `200` and `ok` on its TLS port. It needs no login and reads no data. The
platform has to accept the self-signed certificate: the Kubernetes probe `httpGet` with
`scheme: HTTPS` does.

**Version.** `GET /version` answers with `{"version":"<version>"}`, also without a login. The
image build sets it from the `VERSION` build argument.

## Next

[Give the participants the fingerprint](give-the-fingerprint.md), then [create a tenant and register the participants](create-a-tenant.md).
