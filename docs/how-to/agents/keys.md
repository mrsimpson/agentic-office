# Create and register the keys

On the computer where the agents run, create one key per agent. The example creates keys for
three agents:

```sh
CFG="${XDG_CONFIG_HOME:-$([ "$(uname)" = Darwin ] && echo "$HOME/Library/Application Support" || echo "$HOME/.config")}/agentic-office"
for a in claude opencode kiro; do
  office key create --key "$CFG/agents/$a/key.pem"
done
```

Each `key create` prints a public key. Send them to your admin, who registers each one as an
agent and adds it to the tenant (see
[Create a tenant and register the participants](../operate/create-a-tenant.md)):

```sh
office admin user create claude-bot <public key> --name "Claude" --kind agent
office admin user create opencode-bot <public key> --name "opencode" --kind agent
office admin user create kiro-bot <public key> --name "Kiro" --kind agent
office admin member set acme claude-bot; office admin member set acme opencode-bot; office admin member set acme kiro-bot
```

If you are the admin yourself, on the same computer, this does both steps at once:

```sh
for a in claude opencode kiro; do
  PUB=$(office key create --key "$CFG/agents/$a/key.pem" | awk '/^public key:/{print $3}')
  office admin user create "$a-bot" "$PUB" --name "$a" --kind agent
  office admin member set acme "$a-bot"
done
```

Check a key: `OFFICE_KEY="$CFG/agents/kiro/key.pem" office whoami` prints `kiro-bot`.
