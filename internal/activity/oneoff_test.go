package activity

import (
	"os"
	"path/filepath"
	"testing"
)

func mkdirs(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// A harness creates ~/Documents/Codex/<date>/<slug> for a single run and names
// it after the first word of the prompt, so it is not a project.
func TestIsOneOffWorkspacePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	oneOff := filepath.Join(home, "Documents", "Codex", "2026-09-26", "s")
	mkdirs(t, filepath.Join(oneOff, "work", "src"))
	if !IsOneOffWorkspacePath(oneOff) {
		t.Errorf("%q should be a one-off workspace", oneOff)
	}
	nested := filepath.Join(oneOff, "work", "src")
	if !IsOneOffWorkspacePath(nested) {
		t.Errorf("%q should be inside a one-off workspace", nested)
	}
}

// The container directories themselves are not one-off workspaces, and neither
// is ordinary work elsewhere.
func TestIsOneOffWorkspacePathExcludesOtherPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	mkdirs(t,
		filepath.Join(home, "Documents", "Codex", "not-a-date"),
		filepath.Join(home, "Documents", "dev", "sheep"),
	)
	for _, path := range []string{
		filepath.Join(home, "Documents", "Codex"),
		filepath.Join(home, "Documents", "Codex", "not-a-date"),
		filepath.Join(home, "Documents", "dev", "sheep"),
		"",
	} {
		if IsOneOffWorkspacePath(path) {
			t.Errorf("%q should not be a one-off workspace", path)
		}
	}
}

// Renaming the binary did not move the data already on disk, so scheduled run
// slots left under the former support directory are still not projects.
func TestIsInternalActivityPathCoversFormerSupportDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// The temp dir is reached through a symlink on macOS and the resolved form
	// is what the path check compares against.
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	support := filepath.Join(resolved, "Library", "Application Support")

	for _, own := range []string{"sheep", "declaw"} {
		slot := filepath.Join(support, own, "support", "runs", "recurring", "pm-daily-review", "2026-09-18", "0900")
		mkdirs(t, slot, filepath.Join(support, own, "ai-agent"))
		if !IsInternalActivityPath(slot) {
			t.Errorf("%s run slot should be internal: %s", own, slot)
		}
		if agent := filepath.Join(support, own, "ai-agent"); !IsInternalActivityPath(agent) {
			t.Errorf("%s ai-agent should be internal", own)
		}
	}
}
