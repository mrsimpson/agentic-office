package contract

// The guard that keeps design assets of the Deutsche Bahn out of the repository. The test does not
// depend on timing.

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repoRoot is the root of the checkout, as the other preview tests reach it.
var repoRoot = filepath.Join("..", "..")

// TestNoDesignAssetsInTheRepository: the repository holds no font file and no encrypted asset, and
// the style sheets that the stage and the portal embed have no @font-face. The DB theme and its
// fonts are DB design assets that must never be committed (scripts/ui-css, section "DB theme bundle").
func TestNoDesignAssetsInTheRepository(t *testing.T) {
	t.Parallel()
	var files []string
	cmd := exec.Command("git", "ls-files", "-z")
	cmd.Dir = repoRoot
	if out, err := cmd.Output(); err == nil {
		for _, f := range strings.Split(string(out), "\x00") {
			if f != "" {
				files = append(files, f)
			}
		}
	} else {
		// No git (a source archive): walk the folder, without what is not ours.
		skip := map[string]bool{"bin": true, "node_modules": true, "third_party": true, ".git": true}
		err := filepath.WalkDir(repoRoot, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && skip[d.Name()] {
				return filepath.SkipDir
			}
			if !d.IsDir() {
				rel, _ := filepath.Rel(repoRoot, p)
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(files) == 0 {
		t.Fatal("found no files in the repository")
	}
	for _, f := range files {
		switch strings.ToLower(filepath.Ext(f)) {
		case ".woff2", ".woff", ".enc":
			if !strings.HasPrefix(f, "third_party/") {
				t.Errorf("%s is a font or an encrypted asset: design assets of the Deutsche Bahn must not be committed", f)
			}
		}
	}
	for _, f := range []string{"hub/stage/web/embed/base.css", "hub/portal/web/embed/base.css"} {
		css, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(css), "@font-face") {
			t.Errorf("%s has @font-face: the committed base ships no fonts", f)
		}
	}
}
