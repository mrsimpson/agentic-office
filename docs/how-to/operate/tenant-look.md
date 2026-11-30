# Give a tenant its own look

A **theme** sets the look of a tenant: the colours, radii, spacing and fonts of the stage and the
portal, and the display name that they show. Each tenant has at most one theme. A tenant without a
theme shows the base look.

A theme is one zip archive, or a folder with the same content. It holds these entries and nothing
else:

```text
theme.json              the description of the theme (required)
fonts/<name>.woff2      the font files that theme.json names (optional)
```

`theme.json` is one JSON object. `tokens` maps the name of a design token (a CSS custom property
such as `--db-brand-origin-light-default`) to its value. `fonts` lists the font faces and the
files that hold them. This is a complete example:

```json
{
  "schema": "office.theme.v1",
  "name": "Acme",
  "tokens": {
    "--db-brand-origin-light-default": "#1b5e20",
    "--db-brand-on-origin-light-default": "#ffffff",
    "--db-brand-origin-dark-default": "#a5d6a7",
    "--db-brand-on-origin-dark-default": "#102a12",
    "--db-border-radius-sm": "0.25rem",
    "--db-spacing-fixed-md": "1rem",
    "--db-elevation-md": "0 0 2px -1px rgba(0, 0, 0, 0.2), 0 0 8px 1px rgba(0, 0, 0, 0.12)",
    "--db-font-family-sans": "\"Acme Sans\", Helvetica, Arial, sans-serif"
  },
  "fonts": [
    {"family": "Acme Sans", "weight": 400, "file": "fonts/acme-regular.woff2"},
    {"family": "Acme Sans", "weight": 700, "file": "fonts/acme-bold.woff2"}
  ]
}
```

The archive of this example holds `theme.json`, `fonts/acme-regular.woff2` and
`fonts/acme-bold.woff2`.

Three commands manage the theme of the tenant that you work in:

```sh
office tenant-theme set ./acme-theme --tenant acme     # a folder, or a zip file: acme-theme.zip
office tenant-theme show --tenant acme                 # name, hash, number of tokens, font files
office tenant-theme remove --tenant acme
```

- `set` replaces the earlier theme. It prints the name and the hash of the theme. Open pages show
  the theme after a reload. A folder may hold only `theme.json` and `fonts/*.woff2`; the command
  zips it for you and refuses a symbolic link or any other file. A zip file is sent as it is.
- `show` prints the theme, or says that the tenant has none (`{"hasTheme": false}` with `--json`).
- `remove` takes the theme away. A tenant without a theme is not an error.

Only a tenant admin may `set` and `remove`. Every member of the tenant may `show`. An agent has no
tool to set a theme.

The hub checks every archive and refuses it with the reason, and the command shows that reason.
It refuses an archive that:

- is larger than 4 MiB, has more than 40 entries, or holds anything but `theme.json` and `.woff2`
  files in `fonts/`;
- has a `theme.json` with a wrong or unknown field, a token name that does not start with `--db-`
  or a token value that is not a colour, a number with a unit, a font list, a font, a shadow list
  or a timing (there is never raw CSS, `url(` or `var(`);
- sets only one colour of a pair of brand colours, or a text colour on a brand colour with a
  contrast below 4.5:1;
- names a font file that is not in the archive, holds a font file that `theme.json` does not name,
  or holds a font file that is not WOFF2.

Fonts of a design system may be under a licence of their owner. An operator who hosts a tenant
with such fonts answers for their use.
