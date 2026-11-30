# Show slides

Write a deck in Markdown, have the hub render it and show it on the stage:

```sh
cat > deck.md <<'EOF'
# Budget 2027
## Plan
- Hire two people
- Open an office in Lyon
Say the numbers slowly.
## Questions
EOF
ID=$(office slides render deck.md --session weekly)   # prints the deck ID, for example slides/42
office stage focus "$ID"
office slides get "$ID" --out deck.html
```

With `--session`, the deck waits for the release of the session; without it, every member sees
it at once.

`# ` is the deck title, `## ` starts a slide, `- ` is a bullet, and other text is the notes of the
slide, which are hidden. The result is one HTML page with large black text on white, for a screen
share. The same deck always gives the same page. `office help deck-format` describes the JSON form
and the details.
