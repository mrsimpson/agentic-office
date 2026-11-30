# Give the participants the fingerprint

With the self-signed certificate, each participant checks it once with `office hub add` (see
[Set up once](../participate/set-up-once.md)). Send them the address of the hub, the tenant and the SHA-256
fingerprint from the log of the hub (`docker logs office-hub` or the output of the hub). They
compare it with the one that `office hub add` shows. They need no file. With a certificate from a
public CA, they need nothing but the address. If a participant has no way to reach the hub when
setting up, send the file `tls.crt` instead; it holds no secret. They store it as the `ca-cert` of
a profile.

## Next

[Create a tenant and register the participants](create-a-tenant.md).
