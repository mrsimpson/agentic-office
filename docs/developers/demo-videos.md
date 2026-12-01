# How the demo videos are made

The films of the page [Videos](https://mrsimpson.github.io/agentic-office/videos/) are not screen recordings that someone made by hand. A tool in
the repository shoots them: it starts a real hub, plays a screenplay against it and cuts a film
from what it saw. So a film can be made again after every change of the office, and it shows the
programs as they are.

This page explains the parts of that tool and what each one does. To make or change a film, read
[`scripts/demo-video/README.md`](../../scripts/demo-video/README.md).

## What is real and what is staged

Everything on the screen comes from the real programs: the hub, the stage, the portal, the session
view of `office meeting join` and the output of every command. The minutes, decisions and wiki
pages that the films show are the data that the commands of the film created.

Some things follow a script:

| Part | In the film | In the shoot |
|---|---|---|
| The voices | Ada, Grace and the narrator speak | Synthetic voices. Nobody speaks into a microphone |
| The transcription | The terminal shows `--mic` | The ears hear the speech clips from a WAV file, and a stand-in for Whisper returns the sentence of the screenplay |
| Memo and Archie in the first film | Two agents work in the meeting | CLI commands that the screenplay types. No model takes part |
| Archie in the second film | An agent finds an earlier decision | A real agent: Claude Code with the role of the archivist template. It decides itself what it looks up and what it says |
| The history of the team | Earlier meetings and wiki pages exist | The shoot creates them with commands before the take |
| The video call | A small window shows the humans in their call | Drawn by the film. No call takes place: the office does not carry sound or picture |
| The mouse and the typing | A pointer moves and commands are typed | The clicks and the commands are real. The pointer is drawn later, and the typing is played |

The cut changes three things and says so. It leaves out a long wait for the agent and shows how
many seconds it left out. It folds a long block of terminal output and marks the place with `[…]`.
Of a running agent, it shows the log of the runner and not what the harness prints next to it.

## The parts

A film is made in two steps: the **shoot** produces footage, and the **render** makes the film
from it.

```text
screenplay ──▶ clock ──▶ shoot ──▶ footage ──▶ film page ──▶ render ──▶ video, web page
                           ▲                                   ▲
                    voices (speech clips)               sound (speech + music)
```

### The screenplay

One file per film holds the whole story: the cast, what the team knew before, the take, and the
texts of the title cards. The take is a list of beats in the order in which they happen: the
narrator says a sentence, a human says a sentence, someone types a command, presses a key or
clicks a link, and a scene starts with a new headline and a new layout of the windows.

### The clock

The screenplay gives no times. The clock sets them from the order of the beats and from the real
length of every spoken sentence. Speech and actions run in two lanes next to each other: an action
after a sentence of the narrator starts with that sentence, an action after a sentence of a human
waits until the human has finished, and a scene starts when both lanes are done. So a film has no
dead air, no two voices speak at once, and a changed sentence moves everything after it.

### The shoot

The shoot plays the take in real time against real processes:

- **The hub and the cast.** It starts a hub in a working directory, creates a key and a user for
  every member of the cast, and plays the history of the team: earlier meetings with their
  decisions, and the wiki pages that a curator made of them.
- **The terminals.** Two terminal pages show what a terminal would show. One runs Ada's session
  view in a pseudo terminal, so the real program draws it. The other one shows the commands of the
  agents: the shoot types each command, runs it and prints its real output.
- **The humans.** For each human, the shoot builds one WAV file that is silent except where the
  screenplay has a sentence. There it holds the speech clip of that sentence. The ears play the
  file instead of a microphone, find each sentence and send it, as they do in a real meeting.
- **The agent.** In the film about the archivist, `office agent run` starts the team agent with a
  real harness. Beats that wait for the agent take as long as the agent takes, and the beats after
  them move. On a computer without Claude Code, a small stand-in for the harness plays the agent:
  it speaks the same protocol with the runner and calls the real office tools, but rules of the
  screenplay decide what it does.
- **The cameras.** Three cameras take screenshots of Ada's terminal, of the agent terminal and of
  the browser, as fast as they can, and keep a picture only when it differs from the one before.
- **The check.** After the take, the shoot reads the session log. It fails when a sentence of the
  screenplay is missing or has another text. It moves each voice of the film to the moment at which
  the ears heard it, and it shoots again when the ears started too far from the plan.

The result is the footage: the pictures, and one file that says what happened when.

### The voices and the music

Every spoken sentence is one speech clip, made with ElevenLabs. A clip is named after its voice
and its text, so a changed sentence gets a new clip and an unchanged one is never made twice. The
clips are committed. So is the music, one piece for both films, made with the music generator of
ElevenLabs from a description. Nobody needs a key to make the films as they are.

### The film page

The film itself is a web page. For any second, it draws the picture of that second from the
footage: the windows with the newest picture of each camera, the headline of the scene, the words
of the speaker, the key that someone presses, the mouse pointer and the title cards. Nothing on
the page moves by itself, so the same second always gives the same picture.

### The render

The render asks the film page for one picture after the other, thirty for each second, and
encodes them as a video. It mixes the sound from the speech clips at their times and from the
music, which steps back while someone speaks. The same page also plays by itself: with the footage
and the sound next to it, it is a film in a browser, with chapters, and needs no render at all.

## Why this way

- **A film stays true.** A recording made by hand is out of date after the next change of a
  page. This one is made again with one command, from the programs as they are.
- **The story is text.** A new sentence, another order or a new scene is a change in one file
  that a reviewer can read.
- **Mistakes show.** The shoot fails when the meeting did not go as the screenplay says. A film
  cannot show something that did not happen.
