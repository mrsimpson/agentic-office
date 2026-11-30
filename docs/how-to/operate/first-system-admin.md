# The first system admin

The hub has two kinds of admins. A **system admin** runs the hub: creates tenants and users and
names other system admins. A **tenant admin** runs one tenant: adds and removes its members. A
**tenant** is one organisation with its own repository; its sessions and records are visible only
to its members.

**A system admin is never a member of a tenant**, and a member is never made a system admin. If
you run the hub and also work in a tenant, use two users with two different keys.

You are the first system admin. Give this user a name that tells it apart from the users who work
in a tenant, for example `root`, and create its key on **your own computer** first:

```sh
office key create        # prints "public key: …"
```

## Next

Start the hub, [with the binary](start-the-hub.md) or [as a container](start-the-hub-as-a-container.md).
