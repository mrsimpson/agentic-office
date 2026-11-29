package bundle

import (
	"regexp"
	"strings"
)

// The value types of a token (see the package documentation). Every expression is anchored and
// matches ASCII only, so a value that matches holds none of the characters that could end a
// declaration or a rule: no ";", braces, quotes outside a font name, backslash, "@" or "<".
const (
	reNum    = `[+-]?(?:\d+(?:\.\d+)?|\.\d+)`
	reLen    = reNum + `(?:px|rem|em)?`
	reFamQ   = `"[A-Za-z0-9][A-Za-z0-9 -]{0,63}"`
	reFamW   = `[A-Za-z][A-Za-z0-9-]{0,63}`
	reFamily = `(?:` + reFamQ + `|` + reFamW + `)`
	reList   = reFamily + `(?:\s*,\s*` + reFamily + `){0,7}`
	reRGB    = `rgba?\(\s*` + reNum + `%?\s*,\s*` + reNum + `%?\s*,\s*` + reNum + `%?\s*(?:,\s*` + reNum + `%?\s*)?\)`
	reHex    = `#(?:[0-9A-Fa-f]{3}|[0-9A-Fa-f]{6}|[0-9A-Fa-f]{8})`
	reShadow = `(?:inset )?` + reLen + `(?: ` + reLen + `){1,3} (?:` + reHex + `|` + reRGB + `)`
	reDur    = reNum + `m?s`
)

var (
	colourRE = regexp.MustCompile(`\A` + reHex + `\z`)
	numberRE = regexp.MustCompile(`\A` + reNum + `(?:px|rem|em|%|ms|s|deg|vw|vh)?\z`)
	listRE   = regexp.MustCompile(`\A` + reList + `\z`)
	fontRE   = regexp.MustCompile(`\A(?:normal|bold|bolder|lighter|[1-9]00) ` + reNum + `(?:px|rem|em)(?:/` + reNum + `(?:px|rem|em)?)? ` + reList + `\z`)
	shadowRE = regexp.MustCompile(`\A` + reShadow + `\z`)
	timingRE = regexp.MustCompile(`\A(?:` + reDur + ` )?cubic-bezier\(\s*` + reNum + `\s*,\s*` + reNum + `\s*,\s*` + reNum + `\s*,\s*` + reNum + `\s*\)(?: normal both)?\z`)
)

// maxShadows is the most shadows in one value.
const maxShadows = 6

// validValue reports whether v has one of the types of a token value and is not too long.
func validValue(v string) bool {
	if v == "" || len(v) > MaxValueLen {
		return false
	}
	switch {
	case colourRE.MatchString(v), numberRE.MatchString(v), listRE.MatchString(v), fontRE.MatchString(v), timingRE.MatchString(v):
		return true
	}
	return validShadows(v)
}

// validShadows reports whether v is a comma separated list of shadows. A comma inside the
// brackets of rgba() does not separate two shadows.
func validShadows(v string) bool {
	var items []string
	depth, start := 0, 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return false
			}
		case ',':
			if depth == 0 {
				items = append(items, v[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return false
	}
	items = append(items, v[start:])
	if len(items) > maxShadows {
		return false
	}
	for _, it := range items {
		if !shadowRE.MatchString(strings.TrimSpace(it)) {
			return false
		}
	}
	return true
}
