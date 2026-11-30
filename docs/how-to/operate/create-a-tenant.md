# Create a tenant and register the participants

Create a tenant and name its first tenant admin, a user who is not a system admin. Each participant
sends you their public key (see [Join a meeting](../participate/index.md)). You register it from your
computer, then you or the tenant admin adds the user to the tenant. Registering a user and adding
it to a tenant are two steps, so one user can work in several tenants:

```sh
office admin user create grace <public key> --name "Grace Hopper" --kind human
office admin user create minutes-bot <public key> --name "Minute Bot" --kind agent
office admin tenant create acme grace --name "Acme Corp"          # grace is the first tenant admin
office admin member set acme minutes-bot                          # the tenant admin may do this too
```

Who may do what: a **system admin** creates, lists and removes users and tenants, names system
admins and manages the members of any tenant. A **tenant admin** manages the members of the own
tenant (`admin member set` and `remove`); a member lists them (`admin member list`). Everything
else fails with `permission_denied`. A tenant that you are not a member of looks as if it did not
exist (`not_found`), even to a system admin. Every call about meetings, records, tasks and slides
names its tenant: the client sends the tenant of the hub profile, of `--tenant` or of
`OFFICE_TENANT`.

`office admin member set <tenant> <user> --role tenant-admin` makes a member a tenant admin.
`office admin member remove <tenant> <user>` ends a membership, and `office admin member list <tenant>`
lists the members. `office admin tenant list` and `office admin tenant remove <tenant>` list and end
tenants, `office admin user list` and `office admin user remove <user>` do the same for users.
Removing ends the validity and keeps the record, so an ID is never used again. A tenant always
keeps at least one tenant admin, and the hub at least one system admin.

`office admin key add <user> <public key>` adds a further key to a user. `office admin key revoke <key-id>` revokes a key.
The last key of a user cannot be revoked.

Every user has a web portal in the browser. It shows what your key may see: your tenants, the
wiki of a tenant on its start page and the sessions of a tenant in which you took part (a tenant
admin sees all of them) on a page of their own, both to its members (see
[Work on documents](../participate/documents.md)), the members of a tenant to its
tenant admins, and the administration to system admins. There a system
admin lists all users and keys, creates a user or adds a key with a form, and revokes a key after a
confirmation, and sees the tenants and the system admins, read only. Tenants and memberships stay
with the commands above:

```sh
office portal link                # opens the tenant you work in
office portal link --tenant ""    # opens the start page, for example as a system admin
office portal link --open         # also opens the link in your default browser
```

The command prints a link. Open it in a browser within a few minutes: the link works once. With
`--open`, the command opens it for you. The
portal then stays open for one hour. After that, or if you see `Portal link not valid` or `Session
ended`, run `office portal link` again. A system admin is no member of a tenant, so it opens the
start page.

## Next

Optional: [give the tenant its own look](tenant-look.md). Then the participants can [set up their client](../participate/set-up-once.md).
