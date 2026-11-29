package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Schema is the name of the format, in the field "schema" of theme.json.
const Schema = "office.theme.v1"

// The names of the entries of a bundle.
const (
	ThemeFile = "theme.json"
	FontDir   = "fonts"
)

// The limits of a bundle (see the package documentation).
const (
	MaxZipBytes       = 4 << 20
	MaxUnpackedBytes  = 8 << 20
	MaxEntries        = 40
	MaxThemeJSONBytes = 1 << 20
	MaxFontBytes      = 2 << 20
	MaxFonts          = 32
	MaxTokens         = 2000
	MaxNameLen        = 64
	MaxTokenNameLen   = 80
	MaxValueLen       = 200
)

// MinContrast is the contrast ratio of WCAG 2 for normal text (level AA).
const MinContrast = 4.5

// Error is a failed check. Check names the check; Msg says what is wrong, without the content of
// the bundle.
type Error struct {
	Check string
	Msg   string
}

func (e *Error) Error() string { return "theme check " + e.Check + " failed: " + e.Msg }

func fail(check, format string, a ...any) error {
	return &Error{Check: check, Msg: fmt.Sprintf(format, a...)}
}

// Font is one font face of a theme.
type Font struct {
	// Family is the name of the font family, for example "Acme Sans".
	Family string
	// Weight is 100, 200, ... or 900.
	Weight int
	// Style is "normal" or "italic".
	Style string
	// File is the name of the font file without its directory, for example "acme-regular.woff2".
	File string
}

// Bundle is a theme that passed every check. It never changes.
type Bundle struct {
	name   string
	tokens map[string]string
	names  []string // the token names, sorted
	fonts  []Font   // sorted
	files  map[string][]byte
	hash   string
}

// Name is the name of the theme.
func (b *Bundle) Name() string { return b.name }

// Hash identifies the content of the theme: the accepted values and the font files. The same
// content has the same hash, however the archive was packed. It is 32 lowercase hex digits.
func (b *Bundle) Hash() string { return b.hash }

// Tokens returns a copy of the accepted tokens.
func (b *Bundle) Tokens() map[string]string {
	out := make(map[string]string, len(b.tokens))
	for k, v := range b.tokens {
		out[k] = v
	}
	return out
}

// Fonts returns the font faces, ordered by family, weight, style and file.
func (b *Bundle) Fonts() []Font { return slices.Clone(b.fonts) }

// FontFile returns the content of the font file with the name file (Font.File).
func (b *Bundle) FontFile(file string) ([]byte, bool) {
	data, ok := b.files[FontDir+"/"+file]
	return data, ok
}

// Files returns the files of the bundle as the archive stores them, by path relative to the root
// of the bundle: "theme.json" and "fonts/<name>.woff2". FromFiles reads them back.
func (b *Bundle) Files() map[string][]byte {
	out := make(map[string][]byte, len(b.files))
	for k, v := range b.files {
		out[k] = v
	}
	return out
}

var (
	fontPathRE = regexp.MustCompile(`\Afonts/[A-Za-z0-9][A-Za-z0-9_-]{0,63}\.woff2\z`)
	tokenRE    = regexp.MustCompile(`\A--db-[a-z0-9]+(?:-[a-z0-9]+)*\z`)
	familyRE   = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9 -]{0,63}\z`)
	prefixRE   = regexp.MustCompile(`\A[A-Za-z0-9/._~-]*\z`)
)

// FromZip checks a zip archive and returns the theme in it.
func FromZip(data []byte) (*Bundle, error) {
	files, err := unzip(data)
	if err != nil {
		return nil, err
	}
	return FromFiles(files)
}

// unzip checks the archive and returns its files by path.
func unzip(data []byte) (map[string][]byte, error) {
	if len(data) > MaxZipBytes {
		return nil, fail("size", "the archive has more than %d bytes", MaxZipBytes)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, fail("archive", "the bundle is not a readable zip archive")
	}
	if len(zr.File) > MaxEntries {
		return nil, fail("entries", "the archive has more than %d entries", MaxEntries)
	}
	files := map[string][]byte{}
	seen := map[string]bool{}
	var total int
	for i, f := range zr.File {
		n := i + 1
		name := strings.TrimSuffix(f.Name, "/")
		if !cleanEntryName(f.Name, name) {
			return nil, fail("path", "entry %d has a path that is not allowed (empty, absolute, with \"..\", with a backslash or with control characters)", n)
		}
		mode := f.Mode()
		isDir := strings.HasSuffix(f.Name, "/")
		if mode&fs.ModeSymlink != 0 || (!isDir && !mode.IsRegular()) || (isDir && !mode.IsDir()) {
			return nil, fail("entry-type", "entry %d is a link or another special file", n)
		}
		if seen[name] {
			return nil, fail("duplicate", "entry %d has the same path as an earlier entry", n)
		}
		seen[name] = true
		if isDir {
			if name != FontDir {
				return nil, fail("entry", "entry %d is a directory other than %s/", n, FontDir)
			}
			continue
		}
		limit := MaxFontBytes
		switch {
		case name == ThemeFile:
			limit = MaxThemeJSONBytes
		case !fontPathRE.MatchString(name):
			return nil, fail("entry", "entry %d is not allowed: a bundle holds %s and %s/<name>.woff2 only", n, ThemeFile, FontDir)
		}
		if f.UncompressedSize64 > uint64(limit) {
			return nil, fail("size", "entry %d is larger than %d bytes", n, limit)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fail("archive", "entry %d cannot be read", n)
		}
		body, err := io.ReadAll(io.LimitReader(rc, int64(limit)+1))
		_ = rc.Close()
		if err != nil {
			return nil, fail("archive", "entry %d cannot be read", n)
		}
		if len(body) > limit {
			return nil, fail("size", "entry %d is larger than %d bytes", n, limit)
		}
		if total += len(body); total > MaxUnpackedBytes {
			return nil, fail("size", "the entries have more than %d bytes together", MaxUnpackedBytes)
		}
		files[name] = body
	}
	return files, nil
}

// cleanEntryName reports whether the path of an entry is relative, clean, with slashes only and
// without control characters or ".." elements. name is the path without a trailing slash.
func cleanEntryName(full, name string) bool {
	if name == "" || strings.HasSuffix(name, "/") || path.IsAbs(name) || path.Clean(name) != name || !utf8.ValidString(full) {
		return false
	}
	for _, r := range full {
		if r == '\\' || r < 0x20 || r == 0x7f {
			return false
		}
	}
	return !slices.Contains(strings.Split(name, "/"), "..")
}

type themeJSON struct {
	Schema string            `json:"schema"`
	Name   string            `json:"name"`
	Tokens map[string]string `json:"tokens"`
	Fonts  []fontJSON        `json:"fonts"`
}

type fontJSON struct {
	Family string `json:"family"`
	Weight int    `json:"weight"`
	Style  string `json:"style"`
	File   string `json:"file"`
}

// FromFiles checks the files of a bundle by path ("theme.json", "fonts/<name>.woff2") and returns
// the theme. It makes every check that FromZip makes after unpacking. The archive uses it to read
// a stored theme.
func FromFiles(files map[string][]byte) (*Bundle, error) {
	raw, ok := files[ThemeFile]
	if !ok {
		return nil, fail("theme-json", "the bundle has no %s", ThemeFile)
	}
	for p, data := range files {
		switch {
		case p == ThemeFile:
			if len(data) > MaxThemeJSONBytes {
				return nil, fail("size", "%s is larger than %d bytes", ThemeFile, MaxThemeJSONBytes)
			}
		case fontPathRE.MatchString(p):
			if len(data) > MaxFontBytes {
				return nil, fail("size", "a font file is larger than %d bytes", MaxFontBytes)
			}
		default:
			return nil, fail("entry", "a bundle holds %s and %s/<name>.woff2 only", ThemeFile, FontDir)
		}
	}
	var t themeJSON
	if err := json.Unmarshal(raw, &t, json.RejectUnknownMembers(true)); err != nil {
		// The message of the decoder names fields of the upload, so it is not passed on.
		return nil, fail("theme-json", "%s is not valid JSON of the schema %s: it has a syntax error, an unknown or a duplicate field, or a value of the wrong type", ThemeFile, Schema)
	}
	if t.Schema != Schema {
		return nil, fail("schema", "the field schema must be %q", Schema)
	}
	if err := checkName(t.Name); err != nil {
		return nil, err
	}
	if err := checkTokens(t.Tokens); err != nil {
		return nil, err
	}
	fonts, err := checkFonts(t.Fonts, files)
	if err != nil {
		return nil, err
	}

	b := &Bundle{name: t.Name, tokens: t.Tokens, fonts: fonts, files: map[string][]byte{}}
	for p, data := range files {
		b.files[p] = data
	}
	for k := range b.tokens {
		b.names = append(b.names, k)
	}
	sort.Strings(b.names)
	b.hash = b.computeHash()
	return b, nil
}

func checkName(name string) error {
	if !utf8.ValidString(name) || name == "" || utf8.RuneCountInString(name) > MaxNameLen || strings.TrimSpace(name) != name {
		return fail("name", "the name must be 1 to %d characters, without spaces at its ends", MaxNameLen)
	}
	for _, r := range name {
		if !unicode.IsPrint(r) || strings.ContainsRune("<>&\"'`", r) {
			return fail("name", "the name must hold printable characters only, without < > & \" ' or `")
		}
	}
	return nil
}

func checkTokens(tokens map[string]string) error {
	if len(tokens) == 0 || len(tokens) > MaxTokens {
		return fail("tokens", "the theme must set 1 to %d tokens", MaxTokens)
	}
	names := make([]string, 0, len(tokens))
	for k := range tokens {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if len(k) > MaxTokenNameLen || !tokenRE.MatchString(k) {
			// The name is not echoed: it did not pass its own check.
			return fail("token-name", "a token name must be --db- followed by lowercase letters and digits joined by hyphens, at most %d characters", MaxTokenNameLen)
		}
		if !validValue(tokens[k]) {
			return fail("token-value", "token %s: the value is not of an allowed type (colour, number, font list, font, shadow list or timing) or is too long", k)
		}
	}
	return checkContrast(tokens)
}

// The pairs of colours whose contrast is checked: the fill of a primary button and its label.
var contrastPairs = [][2]string{
	{"--db-brand-origin-light-default", "--db-brand-on-origin-light-default"},
	{"--db-brand-origin-dark-default", "--db-brand-on-origin-dark-default"},
}

func checkContrast(tokens map[string]string) error {
	for _, p := range contrastPairs {
		bg, hasBg := tokens[p[0]]
		fg, hasFg := tokens[p[1]]
		switch {
		case !hasBg && !hasFg:
			continue
		case hasBg != hasFg:
			return fail("contrast", "the tokens %s and %s must be set together", p[0], p[1])
		}
		lbg, err := luminance(p[0], bg)
		if err != nil {
			return err
		}
		lfg, err := luminance(p[1], fg)
		if err != nil {
			return err
		}
		hi, lo := math.Max(lbg, lfg), math.Min(lbg, lfg)
		if ratio := (hi + 0.05) / (lo + 0.05); ratio < MinContrast {
			return fail("contrast", "the tokens %s and %s have the contrast %.2f:1; at least %.1f:1 is needed", p[0], p[1], ratio, MinContrast)
		}
	}
	return nil
}

// luminance returns the relative luminance of WCAG 2 of the opaque hex colour v of the token.
func luminance(token, v string) (float64, error) {
	h := strings.TrimPrefix(v, "#")
	if h == v {
		return 0, fail("contrast", "token %s must be a hex colour", token)
	}
	switch len(h) {
	case 3:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	case 6:
	case 8:
		if !strings.EqualFold(h[6:], "ff") {
			return 0, fail("contrast", "token %s must be opaque", token)
		}
		h = h[:6]
	default:
		return 0, fail("contrast", "token %s must be a hex colour", token)
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, fail("contrast", "token %s must be a hex colour", token)
	}
	lin := func(c uint64) float64 {
		s := float64(c) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(n>>16&0xff) + 0.7152*lin(n>>8&0xff) + 0.0722*lin(n&0xff), nil
}

func checkFonts(in []fontJSON, files map[string][]byte) ([]Font, error) {
	if len(in) > MaxFonts {
		return nil, fail("fonts", "the theme names more than %d font faces", MaxFonts)
	}
	named := map[string]bool{}
	faces := map[string]bool{}
	var out []Font
	for i, f := range in {
		n := i + 1
		if !familyRE.MatchString(f.Family) {
			return nil, fail("font-family", "font %d: the family must be 1 to 64 letters, digits, spaces or hyphens", n)
		}
		if f.Weight < 100 || f.Weight > 900 || f.Weight%100 != 0 {
			return nil, fail("font-weight", "font %d: the weight must be 100, 200, ... or 900", n)
		}
		style := f.Style
		if style == "" {
			style = "normal"
		}
		if style != "normal" && style != "italic" {
			return nil, fail("font-style", "font %d: the style must be normal or italic", n)
		}
		if !fontPathRE.MatchString(f.File) {
			return nil, fail("font-file", "font %d: the file must be %s/<name>.woff2 with a name of letters, digits, _ and -", n, FontDir)
		}
		data, ok := files[f.File]
		if !ok {
			return nil, fail("font-file", "font %d: the file is not in the bundle", n)
		}
		if len(data) < 4 || string(data[:4]) != "wOF2" {
			return nil, fail("font-format", "font %d: the file is not a WOFF2 font", n)
		}
		if named[f.File] {
			return nil, fail("font-file", "font %d: the file is named by an earlier font", n)
		}
		named[f.File] = true
		face := f.Family + "\x00" + strconv.Itoa(f.Weight) + "\x00" + style
		if faces[face] {
			return nil, fail("font-face", "font %d: the family, weight and style are already described", n)
		}
		faces[face] = true
		out = append(out, Font{Family: f.Family, Weight: f.Weight, Style: style, File: strings.TrimPrefix(f.File, FontDir+"/")})
	}
	for p := range files {
		if p != ThemeFile && !named[p] {
			return nil, fail("font-file", "the bundle has a font file that theme.json does not name")
		}
	}
	slices.SortFunc(out, func(a, b Font) int {
		return cmpAll(strings.Compare(a.Family, b.Family), a.Weight-b.Weight, strings.Compare(a.Style, b.Style), strings.Compare(a.File, b.File))
	})
	return out, nil
}

// cmpAll returns the first non-zero comparison.
func cmpAll(cs ...int) int {
	for _, c := range cs {
		if c != 0 {
			return c
		}
	}
	return 0
}

func (b *Bundle) computeHash() string {
	h := sha256.New()
	put := func(s string) {
		// Every part has its length in front, so no two contents have the same input.
		_, _ = io.WriteString(h, strconv.Itoa(len(s))+":"+s)
	}
	put(Schema)
	put(b.name)
	for _, k := range b.names {
		put(k)
		put(b.tokens[k])
	}
	for _, f := range b.fonts {
		put(f.Family)
		put(strconv.Itoa(f.Weight))
		put(f.Style)
		put(f.File)
	}
	paths := make([]string, 0, len(b.files))
	for p := range b.files {
		if p != ThemeFile {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		put(p)
		put(string(b.files[p]))
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// CSS writes the style sheet of the theme: one @font-face rule for each font face and one :root
// rule with the tokens, sorted by name. fontPrefix is put in front of the name of the font file
// in the address of the font, for example "/portal/assets/theme/<hash>/fonts/"; it may hold only
// letters, digits and / . _ ~ -. The output is the same for the same theme and prefix.
func (b *Bundle) CSS(fontPrefix string) ([]byte, error) {
	if !prefixRE.MatchString(fontPrefix) {
		return nil, errors.New("theme: the address prefix of the fonts may hold only letters, digits and / . _ ~ -")
	}
	var s strings.Builder
	s.WriteString("/* " + Schema + " */\n")
	for _, f := range b.fonts {
		fmt.Fprintf(&s, "@font-face {\n  font-family: %q;\n  font-style: %s;\n  font-weight: %d;\n  font-display: swap;\n  src: url(%q) format(\"woff2\");\n}\n",
			f.Family, f.Style, f.Weight, fontPrefix+f.File)
	}
	s.WriteString(":root {\n")
	for _, k := range b.names {
		s.WriteString("  " + k + ": " + b.tokens[k] + ";\n")
	}
	s.WriteString("}\n")
	return []byte(s.String()), nil
}
