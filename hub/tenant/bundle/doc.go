// Package bundle is the theme bundle of a tenant (dec-tenant-theme): the format office.theme.v1,
// the checks that the hub makes at every upload, and the style sheet that the hub writes from the
// values it accepted. It belongs to the building block Tenants (bb-tenants in
// docs/architecture/05-building-blocks.arc42.md). Other parts of the hub reach a stored theme
// through if-tenant-theme (package theme), not through this package.
//
// # The bundle
//
// A bundle is one zip archive. It holds these entries and nothing else:
//
//	theme.json            required: the description of the theme
//	fonts/<name>.woff2    optional: the font files that theme.json names
//
// <name> is 1 to 64 letters, digits, "_" or "-", starting with a letter or digit. The entry
// "fonts/" itself may be in the archive.
//
// # theme.json
//
// theme.json is one JSON object. Every field is required unless it says otherwise. Any other
// field, a duplicate field and a value of the wrong type is an error.
//
//	schema   the text "office.theme.v1"
//	name     the name of the theme: 1 to 64 printable characters, without < > & " ' and `
//	tokens   a map from the name of a design token to its value (1 to 2000 entries)
//	fonts    optional: a list of font faces (at most 32)
//	  family   the name of the font family: 1 to 64 letters, digits, spaces or hyphens
//	  weight   100, 200, ... or 900
//	  style    optional: "normal" (default) or "italic"
//	  file     the path of the font file in the archive, "fonts/<name>.woff2"
//
// A token name is "--db-" followed by lowercase letters and digits, joined by single hyphens, at
// most 80 characters, for example "--db-brand-origin-light-default". A token name is the name of
// a CSS custom property, so a name that the pages do not use does no harm. The hub keeps no list
// of the names that the pages use.
//
// A token value is at most 200 characters and has one of these types. Anything else is rejected:
// there is never raw CSS, no "url(", "var(", "calc(", ";", braces, backslash, comment, quote
// outside of a font name, "@" or "<".
//
//	colour       #rgb, #rrggbb or #rrggbbaa
//	number       a number with an optional unit: px, rem, em, %, ms, s, deg, vw or vh; signed,
//	             with decimals, for example 0, 0.25rem, -4px, 150ms
//	font list    font names separated by commas: a name in double quotes (letters, digits,
//	             spaces and hyphens) or a word of letters, digits and hyphens, for example
//	             "Brand Sans", Helvetica, sans-serif
//	font         a weight (normal, bold, bolder, lighter or 100 to 900), a size with an optional
//	             line height after "/", and a font list, for example
//	             bold 1.25rem/1.4 "Brand Sans", Helvetica, sans-serif
//	shadow list  shadows separated by commas; each has 2 to 4 lengths, an optional "inset", and a
//	             colour that is a hex colour or rgb() or rgba() with numbers, for example
//	             0 0 4px 1px rgba(0, 0, 0, 0.12), 0 0 2px #00000024
//	timing       an optional duration, cubic-bezier(a, b, c, d) with four numbers and an optional
//	             "normal both", for example 0.3s cubic-bezier(0.27, 0.05, 0.4, 0.95)
//
// These types cover every value that the theme of the Deutsche Bahn (@db-ux/db-theme 7.3.1)
// registers, so the package of that theme can be turned into a bundle.
//
// # Contrast
//
// The label on a brand colour must stay readable. If the theme sets a pair of colours, the text
// colour on the brand colour must reach the contrast ratio 4.5:1 of WCAG:
//
//	--db-brand-origin-light-default  with  --db-brand-on-origin-light-default
//	--db-brand-origin-dark-default   with  --db-brand-on-origin-dark-default
//
// A theme sets both colours of a pair or neither; one of them alone is rejected. Both must be
// opaque. No other colour is checked: the hub does not know where the pages use it.
//
// # Limits
//
// The archive has at most 4 MiB and 40 entries; the entries have at most 8 MiB together; theme.json
// has at most 1 MiB and a font file at most 2 MiB. A font file starts with the signature "wOF2".
// Every font file is named in theme.json, and every named file is in the archive.
//
// # The style sheet
//
// Bundle.CSS writes the style sheet: one @font-face rule for each font face and one ":root" rule
// that holds the accepted tokens, sorted by name. The text of the style sheet comes from a
// template and from values that matched the types above; nothing is copied from the bundle
// unchecked. The output depends only on the accepted values and on the address prefix of the
// fonts, so it is the same for the same theme. The page must link the style sheet after the style
// sheet of the base, because both set the tokens on ":root" and the later rule wins.
//
// # Example
//
//	{
//	  "schema": "office.theme.v1",
//	  "name": "Acme",
//	  "tokens": {
//	    "--db-brand-origin-light-default": "#1b5e20",
//	    "--db-brand-on-origin-light-default": "#ffffff",
//	    "--db-brand-origin-dark-default": "#a5d6a7",
//	    "--db-brand-on-origin-dark-default": "#102a12",
//	    "--db-border-radius-sm": "0.25rem",
//	    "--db-spacing-fixed-md": "1rem",
//	    "--db-elevation-md": "0 0 2px -1px rgba(0, 0, 0, 0.2), 0 0 8px 1px rgba(0, 0, 0, 0.12)",
//	    "--db-font-family-sans": "\"Acme Sans\", Helvetica, Arial, sans-serif"
//	  },
//	  "fonts": [
//	    {"family": "Acme Sans", "weight": 400, "file": "fonts/acme-regular.woff2"},
//	    {"family": "Acme Sans", "weight": 700, "file": "fonts/acme-bold.woff2"}
//	  ]
//	}
//
// The archive holds theme.json, fonts/acme-regular.woff2 and fonts/acme-bold.woff2.
//
// # Errors
//
// A failed check returns an *Error. Its message names the check and, for a token, the name of the
// token, but only after the name passed its own check: the name then holds only lowercase letters,
// digits and hyphens. A message never repeats a value, a name that failed its check, or the path
// of an entry (it says "entry 3"). So an error does not carry the content of the bundle.
package bundle
