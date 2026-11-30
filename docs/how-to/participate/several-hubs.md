# Work with several hubs

Add one profile per hub, with its own tenant:

```sh
office hub add lab https://lab.example.org:8740 --tenant research
office hub list                      # the profiles; the active one has a star
```

Choose the hub for one command with `--hub-profile`, or for a shell with a variable:

```sh
office whoami --hub-profile lab
export OFFICE_HUB_PROFILE=lab        # every command in this shell uses the hub "lab"
```

A project can choose its hub too. Put the name into `.office/config.yaml` in the folder where you
start the commands, and check the file in:

```yaml
hub-profile: lab
```

The order is: the default profile in your `config.yaml`, then the project file, then
`OFFICE_HUB_PROFILE`, then `--hub-profile`; the last one wins. `--hub`, `--tenant`, `--ca-cert`
and `--key` still override single values of the profile, for example `--tenant other` if you are a
member of several tenants. `office config show` shows the active profile and where each value
comes from. `office hub remove lab` removes a profile and its stored certificate. Profiles never
hold a secret; the private key stays a file. A profile can name another key file with `key:` in
`config.yaml`.

A profile is a whole hub. It sets the hub, the tenant and the certificate: a value that the
profile leaves out is empty (no tenant, the system roots). The key is the exception: a profile
without a `key` uses the key that is set without a profile. If a profile of the user file and one
of the project file have the same name, they merge key by key.
