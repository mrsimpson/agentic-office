# ui-css

Builds the base style sheet of the stage and the portal (`dec-ui-base`). It is development tooling,
like the docsite: Node.js is needed to run it, not to build the hub. The output is committed.

## Run

```
make ui-css
```

The script reads the pinned packages `@db-ux/core-foundations` and `@db-ux/core-components`
(DB UX Design System version 3, plain style sheets, `package.json` and `package-lock.json`) and
`theme.css`. It writes the same two files into each of the two web packages, because the stage and
the portal each serve their own copy and share no package:

- `hub/stage/web/embed/base.css` and `hub/portal/web/embed/base.css`
- `hub/stage/web/embed/third-party-notices.txt` and `hub/portal/web/embed/third-party-notices.txt`

Do not edit these files. Change `build.js` (the component list) or `theme.css`, run `make ui-css`
and commit the result.

## What goes in

- The tokens and the defaults of the elements from the foundations.
- The style sheet of each component in the list in `build.js`. To use another component, add its
  name to the list.
- `theme.css`: our own theme. It sets system fonts (the base defines no font family) and a neutral
  colour scheme in light and dark. A theme of the DB can replace this file later.

## What stays out

- Fonts and icons: no `@font-face`, no `url()`, no `base64` data. The build fails if one is left.
- The `@property` registrations and the colour, density and font classes. No page uses them.
- Every design asset of Deutsche Bahn. The code is Apache-2.0; the design assets have a separate
  licence that does not allow us to ship them.

The build also fails when a rule reads a custom property that no style sheet defines (except a short
list of properties that the web components would set with scripts).

## DB theme (local, optional)

For people who may use the design of the Deutsche Bahn (DB employees and contractors). It shows the
pages of the stage and the portal with the DB theme and the DB fonts instead of our neutral theme,
so DB can see how the project looks in its own design. Nothing of it is part of the repository or
of a release.

**Licence limit.** The DB theme and the DB fonts are DB Designs under the DB Designs License: for
DB and its contractors only, not to be redistributed. So they are never committed and never shipped.
The build writes only to `bin/ui-db-theme/` (git ignores `bin/`) and refuses any other place. The
folder holds a `LICENSE-NOTICE.txt` that says this. A contract test fails when a font or an
encrypted file is committed, or when a committed `base.css` has an `@font-face`.

**What you need.**

- Node.js.
- `DB_THEME_SRC`: the `node_modules` folder with the decrypted DB fonts. There is no default,
  because a path on one computer does not belong in the repository. Export it in your shell
  profile, or pass it to `make`.

**Get the decrypted fonts.** In an empty folder, with the same `.npmrc` as in your other DB
projects (you need the DB network):

```
npm init -y
npm install --ignore-scripts @db-ux-inner-source/db-theme-fonts
```

Then set `DB_THEME_SRC` to `<that folder>/node_modules`. A DB project that already has the package
works as well. The fonts must be `*.woff2` files; the build stops if it finds only encrypted `*.enc`
files. Tested with `db-theme-fonts` 2.2.0.

**Size.** The first run installs the tool twice. The second install, in `scripts/ui-css/db`, is
about 69 MB, mostly icons that the build does not use. `bin/ui-db-theme/` holds the base style sheet
(about 640 KB, 51 KB gzip) and four font files (about 142 KB).

The theme style sheet comes from the public package `@db-ux/db-theme`, pinned in `db/package.json`
and `db/package-lock.json` (version 7.3.1, the generation of the base 6.5.0). Its style sheets are
not encrypted. The build installs it into `db/node_modules` without running its install scripts.

**Make targets.**

```
make ui-db-theme DB_THEME_SRC=/path/to/a-db-project/node_modules
make ui-dev THEME=db DB_THEME_SRC=...       # same as make ui-dev-db
make ui-preview THEME=db DB_THEME_SRC=...   # same as make ui-preview-db
```

- `ui-db-theme` builds `bin/ui-db-theme/` (`base.css`, `fonts/*.woff2`, `LICENSE-NOTICE.txt`) with
  `build-db.js`. It uses the same component list as `make ui-css` (both read `base.js`), and puts the
  DB theme where our `theme.css` is. It keeps the DB text font in regular and bold and the head
  font in regular and black, and rewrites the font addresses to `fonts/<file>`. The font files are
  copied byte for byte. It leaves out the other `@font-face` rules and the declarations that point to
  images (logos, scrollbar buttons).
- `ui-dev THEME=db` builds the theme and serves the preview with `-theme bin/ui-db-theme`.
- `ui-preview THEME=db` writes the static pages, the theme and the fonts to `bin/ui-preview-db`.
- Any other value of `THEME` is an error. Without `THEME` the targets are as before.

**The preview.** `office-hub preview -theme DIR` serves `DIR/base.css` in place of the built-in
base, and `DIR/fonts/*.woff2` at `/stage/assets/fonts/` and `/portal/assets/fonts/`. The pages then
send their real Content-Security-Policy with `font-src 'self'` added. Without `-theme` the preview
and the hub are unchanged: the pages allow no fonts.

**Never commit the output.** `bin/ui-db-theme/` and `bin/ui-preview-db/` hold DB design assets. Do not
publish them, attach them to an issue or a pull request, or put them into an image or a release.

## Size

Measured with `make ui-css` (version 6.5.0, 26 components): 568,641 bytes raw, 49,233 bytes gzip,
for each copy. The page style sheets (`stage.css`, `portal.css`) come on top. The full bundle of
the components package is 1.36 MB raw.

## Licence

Both packages are licensed under the Apache License 2.0 and have no NOTICE file. The licence
requires that a recipient gets a copy of the licence and that changed files say so. Each
`base.css` starts with a comment that names the packages and the versions and says what changed,
and `third-party-notices.txt` (served next to the style sheet, at `/stage/assets/` and
`/portal/assets/`) holds the notice and the full text of the licence. `LICENSE-Apache-2.0.txt` and
`notice-header.txt` in this folder are the sources of that file.

## Cache

The page style sheets are served with a hash of their content in the file name, for example
`/stage/assets/base-0123456789ab.css`, with a cache lifetime of one year. A changed file has a new
address, so a browser never uses an old copy.
