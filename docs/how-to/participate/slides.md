# Show slides

Write a deck in the Slidev format, store it in the archive and show it on the stage. The hub reads
a part of Slidev and shows it without running Slidev.

```sh
cat > deck.md <<'EOF2'
---
title: Budget 2027
---

# Budget 2027

The plan for next year

---

# Plan

- Hire two people
- Open an office in Lyon

<!--
Say the numbers slowly.
-->
EOF2
office slides create slides/budget.md deck.md --session weekly
office stage focus slides/budget.md
```

The path `slides/<name>.md` is the name of the deck. `stage focus` takes it. With `--session`,
the deck waits for the release of the session; without it, every member sees it at once.

## What the hub supports

- A line `---` ends a slide. A block of fields after it is the front matter of the next slide.
- The field `layout` sets the layout: `default`, `cover`, `intro`, `center`, `section`,
  `statement`, `fact`, `quote`, `end`, `none`, `two-cols` or `two-cols-header`. The two column
  layouts take the lines `::left::` and `::right::`.
- The last HTML comment of a slide holds its speaker notes. The stage hides them.
- Text is Markdown with tables, task lists and code blocks.
- Other Slidev fields, such as `theme`, are accepted and ignored.

The hub refuses HTML, scripts, Vue components such as `<v-click>`, `{{ }}` outside code,
images and unknown layouts. The error names the slide and says why. `office help deck-format`
describes the format.

## Change a deck

Read the version, then change the deck with it:

```sh
office document get slides/budget.md --json    # "version": "3b18e51…"
office slides change slides/budget.md deck.md --base 3b18e51
```

If someone changed the deck first, the hub refuses the change and gives the current version.

## Use Slidev on your computer

The deck is a plain Slidev file. Clone the artifact repository and run `npx slidev
slides/budget.md` for animations and PDF export. The hub does not need Slidev.
