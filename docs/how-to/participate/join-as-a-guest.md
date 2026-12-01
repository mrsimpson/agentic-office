# Join a meeting as a guest

You got an invitation link to a meeting, and you are no member of the team. This page shows how
you get in. You need a browser. To speak, you also need the `office` client; to type, you do not.

## Open the link and wait

1. Open the invitation link in a browser. The link works once: use this browser until the meeting
   is over.
2. Give your name and choose **Ask to join**. A member of the meeting sees your name.
3. Wait. The page shows that you are in the waiting room. Keep it open.

When a member lets you in, the page goes on to the meeting by itself. If the page says that a
member did not let you in, or that the invitation does not work any more, ask the person who
invited you for a new link.

## Read the meeting

The page shows the meeting: who is there, the minutes, what the agents do, and the transcript. You
are marked as a guest, and everyone sees who let you in.

When someone shows a document of the team, you see its name, not its content. You see the content
of what this meeting created.

## Take part: type

Type into the message box and press Enter. Your first message joins you to the meeting, without a
microphone. What you type is a remark of yours that everyone reads.

## Take part: speak

To speak, use the `office` client on your computer ([Get the software](../get-the-software.md)).
Your speech is transcribed on your computer. Only text leaves it, never audio.

1. On the page, choose **Show the command**.
2. Copy the command and run it in a terminal:

   ```sh
   office meeting join 'https://hub.example.org/guest/weekly?client=...' --mic
   ```

You join at once, under the name you gave. You do not wait again: you are admitted already.

- The command works once and for a few minutes. If it is too old, choose **New command** on the page.
- Use a headset. `--language english` sets the language that you speak.
- The terminal shows your sentences. Press `m` to mute and unmute, `o` to take your last sentence
  off the record, and `q` to leave.
- You are in the meeting while the command runs. When it ends, you leave the meeting.
- If the command says that it cannot trust the certificate of the hub, ask the person who invited
  you for the certificate file and add `--ca-cert <file>`.

Keep the page open while you speak: it is where you read the meeting.

### Let a coding agent set it up

If you work with a coding agent, it can prepare your computer while you wait. The waiting room
shows a prompt: copy it to your agent. The agent installs the client and checks the microphone
with the [guide for guests](https://mrsimpson.github.io/agentic-office/guest-setup.md), and then
stops. After a member let you in, the page shows a second prompt that holds the command: give it
to the agent, or run the command yourself.

## Without the page

You can also give the invitation link to the client directly, with your name:

```sh
office meeting join 'https://hub.example.org/guest/weekly?code=...' --name "Grace" --mic
```

The client then waits in the waiting room for you and opens the meeting in your browser after a
member let you in. Use the link in the browser or in the client, not in both: it works once.

## When it ends

A member can remove you at any time. The meeting ends when its last team member leaves. After
that you cannot read or write in it any more.

## Find out more

- `office meeting join --help` explains the command and its options.
- [Speak in a meeting](speak-in-a-meeting.md) explains the microphone and the view in the terminal.
