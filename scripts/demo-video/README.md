# The demo videos

This tool films the product demo videos of the agentic office. It starts a real hub on your
computer, plays a screenplay against it and writes an MP4 file. Run it again and you get the same
film, with the current look of the programs.

It is development tooling in Node.js, like `scripts/ui-css`. It is not a component.

## Make a film

```sh
make demo-video                    # every film
make demo-video FILM=archivist     # one film
```

The films land in `bin/demo-video/`, each in two forms: `<film>.mp4`, a video file, and
`<film>-web/`, a folder with a web page that plays the film in a browser.

| Film | What it shows |
|---|---|
| `office` | A meeting from the first join to the wiki: the ears, the stage, the note taker, off the record, the release, the portal |
| `archivist` | How a team creates the archivist from a template and starts it into a meeting, and how it finds an earlier decision in the wiki |
| `guest` | How a member invites someone from outside for one meeting, how the guest joins with a browser, and how the member lets her in and removes her |

A film of two minutes takes about two minutes to shoot and about five minutes to render.

`make demo-video` also writes a smaller copy of each video and a still picture of it to
`docs/site/media/`, for the start page of the docsite and the README. To show a new film:

1. Commit the still pictures. The videos are not in the repository.
2. Run `make demo-video-publish`. It uploads the videos to the release `demo-videos`, a
   pre-release with a fixed tag that holds only the videos, and creates it if it is not there.
   It needs the GitHub CLI (`gh`) with write access.
3. Build the docsite again, for example with a push to `main`. The build fetches the videos
   from the release. Without them it builds the start page without the films.

**Video or web page?** The video goes where no web page runs: a README on GitHub, a slide, social
media. The web page needs no render, stays sharp at every size, and lets the viewer pause, jump
and pick a chapter. Open `index.html` in a browser, or put the folder on a web server.

You need:

- what `make build` needs (Go, whisper.cpp), because the shoot runs the real programs;
- Node.js 22 or newer, `ffmpeg` and `curl`;
- the browser of Playwright: run `npx playwright install chromium` once in this directory, or set
  `DEMO_VIDEO_CHROMIUM` to a Chromium that you have;
- the tool `script` (util-linux or macOS), which gives a program a terminal;
- the fonts Inter and JetBrains Mono for the intended look. Without them the film uses other
  fonts of your system.

## How it works

A film is made in two steps.

1. **The shoot** (`shoot.js`) starts a hub in `bin/demo-video/<film>/work`, creates the users and
   what the team knew before the film, and plays the take of the screenplay in real time. Three
   cameras take screenshots: Ada's terminal, the agent terminal and the browser. The result is the
   footage: the pictures and `footage.json`, which says what happened when.
2. **The render** (`render.js`) draws the film picture by picture from the footage: the windows,
   the headlines, the title cards. `film/` is the page that draws one picture for any moment.
   `ffmpeg` encodes the pictures.

To change the look only, render again without a new shoot:

```sh
cd scripts/demo-video
node render.js office                  # the video
node render.js office --web            # the web page
node render.js office --sound          # a new mix of the sound; the pictures stay
node render.js office --site           # the copy for the start page of the docsite
node render.js office --still 34,81    # single pictures, to check the look quickly
```

## What is real and what is staged

[How the demo videos are made](../../docs/developers/demo-videos.md) explains the parts of this
tool and says what in a film is real and what follows a script. In short: the programs and their
output are real, the voices are synthetic, and Whisper is replaced by the stand-in of the
end-to-end tests (`office-fakewhisper`, see `tests/README.md`), so the terminal shows `--mic` and
the shoot runs `--wav`.

**Who plays an agent.** The archivist of `archivist` is real when the program `claude` (Claude
Code) is on your computer and logged in: `office agent run` starts the team agent with Claude Code
as its harness. It decides itself what it looks up and what it says, so every shoot differs a
little: in one it raises its hand first, in another it waits until someone asks. Let the narrator
say only what holds in every shoot. Without Claude Code, or with `DEMO_VIDEO_AGENT=script`,
`lib/harness.js` stands in for the harness and follows the rules of the screenplay. The last title
card of the film says which of the two played the agent.

## The sound

A film has a narrator, and each human of the cast has a voice. Agents have no voice: they write.
Every spoken sentence is one MP3 file in `voices/`, made with ElevenLabs and committed, so you
need no key to make the films as they are. `screenplays/voices.js` says who speaks with which
voice. It also names the music: one piece in `music/`, under both films. It plays for the whole
film and steps back while someone speaks; `level` and `duck` set how far.

After you change a spoken text, make its clip:

```sh
cd scripts/demo-video
node voices.js --list                         # what is there and what is missing; calls nobody
ELEVENLABS_API_KEY=... node voices.js         # makes the missing clips
node shoot.js office --plan                   # when who speaks, with the real lengths
```

- The key needs the permission "Text to Speech" only. ElevenLabs refuses its free plan behind a
  proxy or VPN, for example in a cloud session.
- A film with a missing clip is silent: the shoot then uses speech from a test file for the ears,
  and the render says that it left the sound out.
- The shoot refuses a take in which two voices would speak at the same time. `--plan` shows the
  times without a shoot.
- The ears start a moment after the client, and the moment varies. After the take, the shoot
  moves each voice of the film to where the session log says the ears heard it. When the ears
  started more than half a second off, it shoots again.
- A file in `voices/` that no screenplay uses any more can go.

## Change a film or add one

A film is one file in `screenplays/`. It holds the cast, what the team knew before, the take, and
the texts of the title cards. `screenplays/office.js` explains the kinds of beats.

A take lists its beats in order and gives no times. `lib/schedule.js` sets them: a sentence follows
the sentence before it, an action runs next to the narrator or after a human, and a scene starts
when both are done. So a film has no dead air, and a changed text moves everything after it.
`gap`, `after` and `hold` on a beat change the pace at that place. The title cards follow the
narrator in the same way.

- The narrator speaks at a beat with `say`. The title cards have their own lines (`film.intro.say`,
  `film.outro.say`).
- A WAV file cannot wait. So a human joins after a beat with `waitFor` and speaks before the
  next one; the shoot tells you when a sentence breaks this rule.
- When the shoot reports that a beat started late, an action took longer than the clock guessed
  (`lengthOf` in `lib/schedule.js`). The film uses the real times, so a late beat is not wrong,
  only later than planned.
- A click can scroll the new page (`scroll`), to show the part of it that matters.
- A new layout of the windows goes into `LAYOUTS` in `film/film.js`.
- For a new film, add `screenplays/<name>.js` and the name to `FILMS` in the `Makefile`.

| Variable | Default | Meaning |
|---|---|---|
| `DEMO_VIDEO_DIR` | `bin/demo-video` | Where the footage and the films go |
| `DEMO_VIDEO_PORT` | `8749` | Port of the hub of the shoot |
| `DEMO_VIDEO_JOBS` | number of CPUs minus one | Browser pages that render at the same time |
| `DEMO_VIDEO_CHROMIUM` | the browser of Playwright | Another Chromium to use |
| `DEMO_VIDEO_AGENT` | `model` if `claude` is there, else `script` | Who plays an agent that `office agent run` starts |
| `OFFICE_VAD_MODEL` | the model of `make models`, else the small one in whisper.cpp | VAD model of the ears |
