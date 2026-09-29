package paths

import (
	"path/filepath"
	"testing"
)

// Tests and alternate configurations must be able to point the state directory
// somewhere harmless; without this the suite writes into the real store.
func TestRootDirHonorsHomeOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(HomeEnv, dir)

	root, err := RootDir()
	if err != nil {
		t.Fatal(err)
	}
	if root != filepath.Clean(dir) {
		t.Errorf("RootDir() = %q, want %q", root, dir)
	}
}

func TestRootDirFallsBackToUserConfig(t *testing.T) {
	t.Setenv(HomeEnv, "")
	root, err := RootDir()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(root) != "sheep" {
		t.Errorf("RootDir() = %q, want it to end in sheep", root)
	}
}
