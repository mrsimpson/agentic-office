# Documentation site

The documentation site is built with [Starlight](https://starlight.astro.build). It is live at
<https://mrsimpson.github.io/agentic-office/>. The decision is `dec-docsite`; the architecture
only says what the site is. This file says how it works.

## Commands

| Command | What it does |
|---|---|
| `make docs` | Builds the programs, builds the site into `docs/site/dist` and runs all checks |
| `make docs-serve` | Serves the built site at `http://localhost:4321/agentic-office/` |

## How the pages are organised

The site follows [Diátaxis](https://diataxis.fr). Each page has one purpose, and a fact lives on
one page.

| Area | Folder | For the reader who asks |
|---|---|---|
| Tutorial | `docs/tutorials/` | "Show me." |
| How-to guides | `docs/how-to/` | "How do I do X?" |
| Reference | made at build time | "What exactly is X?" |
| Background | `docs/explanation/` | "Why, and how does it fit together?" |
| For developers | `docs/developers/`, `tests/README.md`, `AGENTS.md` | "How do I change the office?" |

The architecture (arc42) is not part of this structure. The site links to it as it is.

## Where the pages come from

- `scripts/prepare.mjs` writes the pages. One Markdown file in `docs/tutorials/`, `docs/how-to/`,
  `docs/explanation/` or `docs/developers/` is one page. Its first heading is its title, and
  `index.md` is the page of its folder. The files read well on GitHub: links between them are
  relative, and the script rewrites them for the site. No generated page is committed.
- The sidebar is `nav` in `site-config.mjs`. The build fails when a page is not in it, or when
  it names a page that does not exist.
- The command reference is made from the output of `office help`, `office help <command>` and
  `office-hub -h`. The list of commands comes from `office help`, so no command can be missing.
  The build of the site therefore builds the programs, and with them whisper.cpp.
- The page "Agent templates" in the reference is the text of the files in
  `hub/tenant/templates/`, with the names from `hub/tenant/templates.go`.
- The architecture is the output of `arc42 build`, added to `dist/architecture/` by
  `scripts/architecture.mjs`, with a link back to the site.
- The demo videos are not in the repository. The start page shows one film, and the page
  "Videos" (`videos-page.mdx`) shows all of them. Both mark each film, and the build fetches its
  video from the release `demo-videos`. It leaves out a film whose video is missing, and says so.
  `scripts/demo-video/README.md` says how to publish a new film.
- `agent/guest-setup.md` is the guide for an agent that prepares the computer of a guest of one
  meeting; `llms.txt` links it, and the page of a meeting names `llms.txt` to a guest.
- `agent/llms.txt` and `agent/agent-setup.md` are the index and the setup guide for agents. The
  build writes them to the root of the site.

### Where to write what

- Steps for one task go to `docs/how-to/`. Do not explain why there: link to `docs/explanation/`.
- Ideas, reasons and the way things fit together go to `docs/explanation/`. Do not give steps
  there: link to a how-to guide. Do not repeat the architecture: link to it.
- Flags, commands and fields come from the programs. Do not copy them into a page.
- The README is the front door for a visitor. It links to the site and holds no instructions.

## The look

`src/styles/theme.css` gives the site the colours of the demo videos: a dark ground with a soft
violet and green light, and one gradient from violet to green. The light theme keeps the gradient
on white. `media/logo.svg` is the mark. `media/favicon.svg` is the icon of the browser tab, with a PNG
copy for browsers that show no SVG icon and one for the home screen of a phone. The start page
(`start-page.mdx`) has classes of its own, which start with `ao-`. Text in JSX is typeset: write a
command with two hyphens in braces, as the start page does.

## Checks

- A broken link or anchor fails the build (`starlight-links-validator`).
- `scripts/check-agent-docs.mjs` fails when the setup guide names a command or flag that the
  programs do not have, when a link in `llms.txt` or in the guide leads nowhere, or when
  `llms.txt` has no title, no summary or does not name the guide first.
- The CI job "Docsite" runs `make docs` when the docs, the help or the site change. It reuses
  the cached whisper.cpp build of the test jobs.

## Publishing

`.github/workflows/docs.yml` publishes on every push to `main` that changes what the site shows.
`scripts/publish-docs.sh` writes the site to the root of the branch `gh-pages`. It keeps
`.nojekyll` and every folder `pr-*/`, because the architecture review of a pull request
(`.github/workflows/architecture-review.yml`) publishes its review site there. The script refuses a
site that contains a `pr-*` folder and retries when a push is rejected.

## Preview of a pull request

`.github/workflows/docs-preview.yml` builds the site of a pull request that changes what the site
shows, publishes it in the folder `pr-<number>-docs/` of the branch `gh-pages` and writes the link
as a comment on the pull request. The folder goes away when the pull request closes. The build
gets the path of the preview in `DOCSITE_BASE`, and `DOCSITE_MEDIA` names the published site: the
preview shows its demo videos and holds no copy of them. A pull request from a fork gets no
preview.

To see such a build on your computer:

```sh
DOCSITE_BASE=/agentic-office/pr-1-docs DOCSITE_MEDIA=https://mrsimpson.github.io/agentic-office make docs
```

## Versions

The versions of Astro, Starlight and the link validator are pinned in `package.json` and
`package-lock.json`. The version of the arc42 CLI is pinned in four places: the `Makefile`,
`tests/architecture/check.go`, `.github/workflows/architecture-review.yml` and `site-config.mjs`.
Change them together.
