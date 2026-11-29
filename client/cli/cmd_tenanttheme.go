package cli

// The commands for the theme of a tenant (dec-tenant-theme): a tenant admin sets, shows and removes
// it, every member shows it. The hub checks the archive and its message reaches the user
// unchanged. The CLI only turns a folder into a zip archive and refuses what cannot be part of one.

import (
	"archive/zip"
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	themeFile = "theme.json"
	fontDir   = "fonts"
	fontExt   = ".woff2"
)

func cmdTenantThemeSet(e *env, _ *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("usage: office tenant-theme set <zip file or folder>")
		}
		archive, err := themeArchive(args[0])
		if err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.SetTenantTheme(e.ctx, archive)
		if err != nil {
			return err
		}
		e.done(map[string]any{"tenantId": e.cfg.Tenant, "name": res.GetName(), "hash": res.GetHash()},
			"set the theme %s (hash %s) of the tenant %s; the pages show it after a reload\n",
			res.GetName(), res.GetHash(), e.cfg.Tenant)
		return nil
	}
}

func cmdTenantThemeShow(e *env, _ *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.GetTenantTheme(e.ctx)
		if err != nil {
			return err
		}
		if !res.GetHasTheme() {
			e.done(map[string]any{"hasTheme": false}, "the tenant %s has no theme\n", e.cfg.Tenant)
			return nil
		}
		type font struct {
			Family string `json:"family"`
			Weight int32  `json:"weight"`
			Style  string `json:"style"`
			File   string `json:"file"`
		}
		fonts := []font{}
		for _, f := range res.GetFonts() {
			fonts = append(fonts, font{f.GetFamily(), f.GetWeight(), f.GetStyle(), f.GetFile()})
		}
		if e.json {
			e.printJSON(map[string]any{"hasTheme": true, "name": res.GetName(), "hash": res.GetHash(),
				"tokens": len(res.GetTokens()), "fonts": fonts})
			return nil
		}
		fmt.Fprintf(e.stdout, "name:   %s\nhash:   %s\ntokens: %d\n", res.GetName(), res.GetHash(), len(res.GetTokens()))
		if len(fonts) == 0 {
			fmt.Fprintln(e.stdout, "fonts:  none")
		}
		for _, f := range fonts {
			fmt.Fprintf(e.stdout, "font:   %s %d %s %s\n", f.Family, f.Weight, f.Style, f.File)
		}
		return nil
	}
}

func cmdTenantThemeRemove(e *env, _ *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		if err := c.RemoveTenantTheme(e.ctx); err != nil {
			return err
		}
		// The hub does not say whether there was a theme: removing none is not an error.
		e.done(map[string]any{"tenantId": e.cfg.Tenant, "removed": true},
			"the tenant %s has no theme now; the pages show the base look after a reload\n", e.cfg.Tenant)
		return nil
	}
}

// themeArchive returns the archive to send: a zip file as it is, or the zip of a folder.
func themeArchive(p string) ([]byte, error) {
	info, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return zipTheme(p)
	}
	return os.ReadFile(p)
}

// zipTheme zips a folder that holds theme.json and fonts/*.woff2 and nothing else. The order of
// the entries is fixed and they carry no time, so the same folder gives the same archive. The CLI
// does not check the content, and not that theme.json is there; the hub does.
func zipTheme(dir string) ([]byte, error) {
	top, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string // the paths of the files, with "/": theme.json first, then the fonts by name
	var fonts []string
	for _, d := range top { // ReadDir sorts by name
		switch {
		case d.Name() == themeFile && d.Type().IsRegular():
			names = append(names, themeFile)
		case d.Name() == fontDir && d.IsDir():
			entries, err := os.ReadDir(filepath.Join(dir, fontDir))
			if err != nil {
				return nil, err
			}
			for _, f := range entries {
				n := path.Join(fontDir, f.Name())
				if !f.Type().IsRegular() || !strings.HasSuffix(f.Name(), fontExt) {
					return nil, themeRefusal(dir, n, f.Type(), "files that end in "+fontExt)
				}
				fonts = append(fonts, n)
			}
		default:
			return nil, themeRefusal(dir, d.Name(), d.Type(), themeFile+" and the folder "+fontDir)
		}
	}
	names = append(names, fonts...)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n)))
		if err != nil {
			return nil, err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// themeRefusal says which entry of the folder cannot be part of a theme and why.
func themeRefusal(dir, name string, mode fs.FileMode, allowed string) error {
	what := "is not allowed"
	switch {
	case mode&fs.ModeSymlink != 0:
		what = "is a symbolic link"
	case mode.IsDir():
		what = "is a folder"
	case !mode.IsRegular():
		what = "is not a regular file"
	}
	return fmt.Errorf("the theme folder %s: %q %s; the folder may hold only %s", dir, name, what, allowed)
}
