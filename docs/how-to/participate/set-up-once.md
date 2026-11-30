# Set up once

Do this once on each computer from which you join meetings. You need the address of the hub, your tenant and the fingerprint of the hub certificate from your admin.

1. Get the client (see [Get the software](../get-the-software.md)). To speak, you also need a
   program that records the microphone: `ffmpeg` on macOS (`brew install ffmpeg`), `parec` on
   Linux (package `pulseaudio-utils`).
2. Add the hub as a **hub profile**. A profile has a name, the address of the hub, your tenant and
   the certificate of the hub. Ask your admin for the address, the tenant and the fingerprint of the
   certificate (the hub logs it at its start):

   ```sh
   office hub add main https://hub.example.org:8740 --tenant acme --default
   ```

   The command connects to the hub and shows the **SHA-256 fingerprint** of its certificate.
   Compare it with the fingerprint from your admin or from the log of the hub. Only if they are
   the same, answer `y`. The client then stores the certificate and writes the profile to
   `config.yaml` in your configuration folder (`$CFG/client` below). `--default` makes it the
   profile that the client uses when you name none. In a script, pass the fingerprint instead of
   answering: `--fingerprint <sha256>`. A hub with a certificate from a public certificate
   authority needs no stored certificate and no question.

3. Create your key and send the public key to your admin:

   ```sh
   office key create
   ```

4. After the admin has registered you and added you to the tenant, check it: `office whoami` prints
   your participant ID.

Your private key stays in `$CFG/client/key.pem`. It never leaves your computer. `$CFG` is the
folder of the client on your computer:

```sh
CFG="${XDG_CONFIG_HOME:-$([ "$(uname)" = Darwin ] && echo "$HOME/Library/Application Support" || echo "$HOME/.config")}/agentic-office"
```

## Next

[Speak in a meeting](speak-in-a-meeting.md), or follow the meeting from a shell: [Read the log and act from a shell](read-the-log.md).
