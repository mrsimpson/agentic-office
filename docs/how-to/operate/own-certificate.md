# Use your own certificate

With a certificate from your own authority or from Let's Encrypt, clients need no stored
certificate. Start the hub with the files and its public address:

```sh
office-hub -tls-cert /etc/office/fullchain.pem -tls-key /etc/office/privkey.pem \
  -public-url https://office.example.org:8740 -signing-key … -addr 0.0.0.0:8740
```

- The certificate file is PEM and may hold the whole chain. The key file is PEM (PKCS #8, PKCS #1
  or SEC 1). Or put both into the data directory as `tls.crt` and `tls.key`: the hub never
  overwrites existing files.
- Participants then trust the system roots: they use `office hub add` without a stored
  certificate (see [Set up once](../participate/set-up-once.md)), or give no certificate file.
- `-public-url` is the address in stage links. It defaults to `https://<listen address>`.
- The hub reads the certificate at start. Restart it after you renew the certificate.

The self-signed certificate of the hub is valid for 820 days, because macOS and the browsers on
it reject server certificates that are valid for more than 825 days. The hub warns at start when
its certificate is valid for longer. Delete `tls.crt` and `tls.key` and restart to get a new one.
A client with a certificate file trusts only the certificates in that file, not the system roots.
