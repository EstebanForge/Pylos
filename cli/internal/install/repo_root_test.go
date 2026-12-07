package install

import (
	"os"
	"path/filepath"
	"testing"
)

// repoRoot walks up from the working directory until it finds the
// checkout root: the directory holding the pylos/ ledger tree. Fixed
// .. counting breaks when go test runs anywhere but the package dir.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "pylos", "manifests", "pylos.yaml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no pylos ledger above the working directory")
		}
		dir = parent
	}
}
