package projects

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mkrepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// Agents are run from whatever subdirectory suits the task, so a record is
// attributed to the repository rather than registering heydata-2, heydata-3
// and heydata-4 for a single checkout.
func TestProjectPathForActivityUsesRepositoryRoot(t *testing.T) {
	root := t.TempDir()
	mkrepo(t, root)
	nested := filepath.Join(root, "platformnew", "src")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := projectPathForActivity(nested); got != root {
		t.Errorf("path = %q, want %q", got, root)
	}
}

// A directory outside any repository stays itself.
func TestProjectPathForActivityKeepsNonRepositoryPath(t *testing.T) {
	dir := t.TempDir()
	if got := projectPathForActivity(dir); got != dir {
		t.Errorf("path = %q, want %q", got, dir)
	}
}

// Dependencies carry their own repositories; a chat inside one must not be
// attributed to the dependency.
func TestRepositoryRootIgnoresVendoredTrees(t *testing.T) {
	root := t.TempDir()
	vendored := filepath.Join(root, "node_modules", "pkg")
	if err := os.MkdirAll(vendored, 0o755); err != nil {
		t.Fatal(err)
	}
	mkrepo(t, vendored)
	if _, ok := repositoryRoot(vendored); ok {
		t.Error("node_modules tree should not be a project root")
	}

	dotted := filepath.Join(root, ".nvm", "versions")
	if err := os.MkdirAll(dotted, 0o755); err != nil {
		t.Fatal(err)
	}
	mkrepo(t, filepath.Join(root, ".nvm"))
	if _, ok := repositoryRoot(dotted); ok {
		t.Error("dot-directory tree should not be a project root")
	}
}

// Several discovered subdirectories of one repository fold into a single
// project, keeping the most recent activity.
func TestCollapseDiscoveredSubdirectories(t *testing.T) {
	root := t.TempDir()
	recent := time.Now().UTC()
	projects := map[string]Project{
		"heydata-4": {Name: "heydata-4", Path: root, Discovered: true},
		"heydata":   {Name: "heydata", Path: filepath.Join(root, "heydata"), Discovered: true, LastActivityAt: recent, LastHarness: "claude"},
		"heydata-2": {Name: "heydata-2", Path: filepath.Join(root, "heydata", "platformnew"), Discovered: true},
	}
	mkrepo(t, root)

	if !collapseDiscoveredSubdirectories(projects) {
		t.Fatal("expected a change")
	}
	if len(projects) != 1 {
		t.Fatalf("projects = %d, want 1: %v", len(projects), projects)
	}
	// The survivor is renamed after the repository directory now that the
	// duplicates which forced a numeric suffix are gone.
	var survivor Project
	for _, project := range projects {
		survivor = project
	}
	if survivor.Path != root {
		t.Fatalf("survivor path = %q, want %q", survivor.Path, root)
	}
	if want := sanitizeName(filepath.Base(root)); survivor.Name != want {
		t.Errorf("survivor name = %q, want %q", survivor.Name, want)
	}
	if !survivor.LastActivityAt.Equal(recent) {
		t.Error("the most recent activity should carry over to the survivor")
	}
	if survivor.LastHarness != "claude" {
		t.Errorf("last harness = %q, want claude", survivor.LastHarness)
	}
}

// A project the user tracked on purpose keeps its exact path even inside a
// repository.
func TestCollapseLeavesTrackedProjectsAlone(t *testing.T) {
	root := t.TempDir()
	mkrepo(t, root)
	nested := filepath.Join(root, "sub")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	projects := map[string]Project{
		"root":    {Name: "root", Path: root, Discovered: true},
		"tracked": {Name: "tracked", Path: nested, Discovered: false},
	}
	collapseDiscoveredSubdirectories(projects)
	if got, ok := projects["tracked"]; !ok || got.Path != nested {
		t.Errorf("tracked project should keep %q, got %v", nested, projects)
	}
}
