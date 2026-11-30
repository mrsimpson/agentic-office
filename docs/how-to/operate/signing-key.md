# The signing key

The hub signs the tree heads of the meeting logs. A tree head is a short proof that a log has not
changed. You give the hub the signing key at every start with `-signing-key FILE`. The hub never
creates a signing key by itself, and it does not start without the flag, or if the file is
missing, broken or readable by others.

- `office-hub keygen FILE` creates the file once. It writes the private key with mode 0600, prints
  the public key and refuses to overwrite an existing file.
- The hub logs the public key at start: `signing key of tree heads …`.
- Keep the file with your other secrets and back it up. Start the hub with the same file every
  time. If you replace it, tree heads that were signed with the old key no longer verify.
- How clients pin the public key of the hub is still open (issue #41).
