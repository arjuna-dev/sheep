package projects

import (
	"os"
	"path/filepath"
	"testing"
)

// Codex writes scratch directories under ~/.codex/visualizations. Activity
// discovery used to register them as projects, leaving UUID-named junk in the
// registry. Loading now prunes those, but only when they were auto-discovered.
func TestLoadRegistryPrunesCodexScratchProjects(t *testing.T) {
	dir := t.TempDir()
	registryPath := filepath.Join(dir, "projects.json")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	scratch := filepath.Join(home, ".codex", "visualizations", "2026", "08", "03", "019fc67e-4526-7380-b508-87a5ea778130")
	kept := filepath.Join(dir, "real-project")

	raw := `{"projects":{
      "019fc67e-4526-7380-b508-87a5ea778130":{"name":"019fc67e-4526-7380-b508-87a5ea778130","path":"` + scratch + `","source":"activity:codex local files","linked":true,"discovered":true},
      "real-project":{"name":"real-project","path":"` + kept + `","linked":true,"discovered":true},
      "manual-scratch":{"name":"manual-scratch","path":"` + scratch + `","linked":true,"discovered":false}
    }}`
	if err := os.WriteFile(registryPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	manager := &Manager{registryPath: registryPath}
	registry, err := manager.loadRegistry()
	if err != nil {
		t.Fatalf("loadRegistry() error: %v", err)
	}
	if _, found := registry.Projects["019fc67e-4526-7380-b508-87a5ea778130"]; found {
		t.Error("auto-discovered codex scratch project was not pruned")
	}
	if _, found := registry.Projects["real-project"]; !found {
		t.Error("real project was pruned")
	}
	// Hand-tracked entries are the user's choice, even in a scratch location.
	if _, found := registry.Projects["manual-scratch"]; !found {
		t.Error("manually tracked project was pruned")
	}
}
