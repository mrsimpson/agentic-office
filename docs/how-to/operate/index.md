# Run a hub

The operator does this once per team. The hub must be reachable by all participants on one
port, by default 8740. Below, `hub.example.org` stands for the name of your server.

Run the hub as a binary (on Linux or macOS) or as a container with Docker or Podman. **On a Mac,
use the binary.** It runs directly on macOS, without a virtual machine. Apple's `container`
is not a good base for a hub yet: in our tests its service stopped answering, and `container exec`
and `container system stop` hung (see [Troubleshooting](../troubleshooting.md)).

## The steps

1. [The first system admin](first-system-admin.md)
2. [Start the hub with the binary](start-the-hub.md), or [as a container](start-the-hub-as-a-container.md)
3. [The signing key](signing-key.md) and [your own certificate](own-certificate.md)
4. [When the hub restarts](restart-the-hub.md)
5. [Give the participants the fingerprint](give-the-fingerprint.md)
6. [Create a tenant and register the participants](create-a-tenant.md)
7. [Give a tenant its own look](tenant-look.md)

To call the hub without the client, see [Call the hub directly](call-the-hub-directly.md).
