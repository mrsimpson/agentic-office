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
  colour scheme in light and dark. Another theme can replace this file later.

## What stays out

- Fonts and icons: no `@font-face`, no `url()`, no `base64` data. The build fails if one is left.
- The `@property` registrations and the colour, density and font classes. No page uses them.
- Every design asset of Deutsche Bahn. The code is Apache-2.0; the design assets have a separate
  licence that does not allow us to ship them.

The build also fails when a rule reads a custom property that no style sheet defines (except a short
list of properties that the web components would set with scripts).

## DB theme bundle

`theme-bundle.js` turns the theme of the Deutsche Bahn into a theme bundle folder. A tenant admin
uploads it with `office tenant-theme set` (`dec-tenant-theme`). The hub then serves the DB look for
that tenant only. Nothing of it is part of the repository or of a release.

**What it does.** It reads every design token that `@db-ux/db-theme` registers with an initial value
and copies four DB font files (the text font in regular and bold, the head font in regular and
black) byte for byte. It checks the result against the rules of the bundle format and writes:

- `bin/ui-theme-db/theme.json` and `bin/ui-theme-db/fonts/*.woff2`: the bundle
- `bin/ui-theme-db.LICENSE-NOTICE.txt`: the licence notice, next to the folder because the folder
  holds only what the CLI accepts

**Size.** With `@db-ux/db-theme` 7.3.1 and `db-theme-fonts` 2.2.0 the bundle has 1,103 tokens and
four font files, 212,135 bytes in all.

The script writes only below `bin/` (git ignores it) and refuses any other place. The hub does the
real check at the upload.

**Licence limit.** The DB theme and the DB fonts are DB Designs under the DB Designs License: for
DB and its contractors only, not to be redistributed. Never commit or publish the output. Do not
attach it to an issue or a pull request, or put it into an image or a release. A contract test
fails when a font or an encrypted file is committed, or when a committed `base.css` has an
`@font-face`.

**What you need.**

- Node.js.
- `DB_THEME_SRC`: the `node_modules` **folder** that holds `@db-ux-inner-source/db-theme-fonts`
  (or `@db-ux/db-theme-fonts`). It is not the package folder inside it. The font files must be at
  `<DB_THEME_SRC>/@db-ux-inner-source/db-theme-fonts/build/assets/*.woff2`. There is no default,
  because a path on one computer does not belong in the repository.

**Get the decrypted fonts.** In an empty folder, with the same `.npmrc` as in your other DB
projects (you need the DB network):

```
npm init -y
npm install --ignore-scripts @db-ux-inner-source/db-theme-fonts
```

Then set `DB_THEME_SRC` to `<that folder>/node_modules`. A DB project that already has the package
works as well. The fonts must be `*.woff2` files; the script stops if it finds only encrypted
`*.enc` files. Tested with `db-theme-fonts` 2.2.0.

**Run.**

```
make ui-theme-db DB_THEME_SRC=/path/to/a-db-project/node_modules
office tenant-theme set bin/ui-theme-db
```

The tokens come from the public package `@db-ux/db-theme`, pinned in `db/package.json` and
`db/package-lock.json` (version 7.3.1). Its style sheets are not encrypted. `make ui-theme-db`
installs it into `db/node_modules` without running its install scripts. That install is about
69 MB, mostly icons that the script does not use.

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
