package app

import (
	"strings"
	"testing"
	"time"

	"github.com/arjuna-dev/sheep/internal/projects"
)

// Selecting a project should expose every action for it on one screen, not
// send the user to a separate settings menu to pin or rename it.
func TestCheckoutProjectOffersFullActionScreen(t *testing.T) {
	project := projects.Project{
		Name:           "repo",
		Path:           "/tmp/repo",
		LastActivityAt: time.Unix(1700000000, 0),
	}
	children := checkoutCommandChildren([]projects.Project{project}, "codex")
	if len(children) != 1 {
		t.Fatalf("children = %d, want 1", len(children))
	}
	actions := children[0].Children

	want := []string{"continue", "change-harness", "pin", "ignore", "alias"}
	if len(actions) != len(want) {
		t.Fatalf("actions = %d, want %d", len(actions), len(want))
	}
	for i, suffix := range want {
		if !strings.HasSuffix(actions[i].Name, " "+suffix) {
			t.Errorf("actions[%d] = %q, want suffix %q", i, actions[i].Name, suffix)
		}
	}

	// Curation actions must dispatch to the real settings command.
	if got, want := actions[2].CommandLine, "/project-settings repo pin on"; got != want {
		t.Errorf("pin command = %q, want %q", got, want)
	}
	if got, want := actions[4].CommandLine, "/project-settings repo give alias"; got != want {
		t.Errorf("alias command = %q, want %q", got, want)
	}
}

// A pinned project offers to unpin, so the label always describes the effect.
func TestActionScreenTogglesReflectCurrentState(t *testing.T) {
	pinned := projects.Project{Name: "repo", Path: "/tmp/repo", Pinned: true, Ignored: true}
	actions := checkoutCommandChildren([]projects.Project{pinned}, "codex")[0].Children

	if got, want := actions[2].CommandLine, "/project-settings repo pin off"; got != want {
		t.Errorf("pin toggle = %q, want %q", got, want)
	}
	if got, want := actions[3].CommandLine, "/project-settings repo ignore off"; got != want {
		t.Errorf("ignore toggle = %q, want %q", got, want)
	}
	if !strings.Contains(actions[2].Description, "Unpin") {
		t.Errorf("description = %q, want it to mention unpinning", actions[2].Description)
	}
}
