package app

import (
	"strings"
	"testing"

	"github.com/arjuna-dev/sheep/internal/conversations"
	"github.com/arjuna-dev/sheep/internal/projects"
)

// The interactive launcher rebuilds its menu after each command inside one
// process, so a pin taken there must be visible on the very next build.
func TestChatPinVisibleOnNextMenuBuild(t *testing.T) {
	// Pin settings must never be written to the developer's registry.
	t.Setenv("SHEEP_HOME", t.TempDir())
	a, err := New()
	if err != nil {
		t.Skip(err)
	}
	chats, err := a.visibleChats()
	if err != nil || len(chats) == 0 {
		t.Skip("no chats")
	}
	target := chats[0]
	if target.Settings.Pinned {
		t.Skip("already pinned")
	}
	if _, err := a.chatSettings([]string{target.ID, "pin", "on"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = a.chatSettings([]string{target.ID, "pin", "off"}) })

	// Same App, as the launcher loop would do.
	after, err := a.visibleChats()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range after {
		if c.ID == target.ID {
			if !c.Settings.Pinned {
				t.Fatalf("pin not visible after rebuild: %s", strings.TrimSpace(c.DisplayTitle()))
			}
			return
		}
	}
	t.Fatal("chat vanished")
}

// The action entry names what selecting it will do, so a pinned item offers
// "unpin" instead of a "pin" that silently toggles.
func TestPinWordFollowsState(t *testing.T) {
	var pinned, unpinned conversations.Decorated
	pinned.Settings.Pinned = true
	if got := chatPinWord(pinned); got != "unpin" {
		t.Errorf("pinned chat word = %q, want unpin", got)
	}
	if got := chatPinWord(unpinned); got != "pin" {
		t.Errorf("unpinned chat word = %q, want pin", got)
	}

	var ignored conversations.Decorated
	ignored.Settings.Ignored = true
	if got := chatIgnoreWord(ignored); got != "unignore" {
		t.Errorf("ignored chat word = %q, want unignore", got)
	}

	if got := projectPinWord(projects.Project{Pinned: true}); got != "unpin" {
		t.Errorf("pinned project word = %q, want unpin", got)
	}
	if got := projectPinWord(projects.Project{}); got != "pin" {
		t.Errorf("unpinned project word = %q, want pin", got)
	}
	if got := projectIgnoreWord(projects.Project{Ignored: true}); got != "unignore" {
		t.Errorf("ignored project word = %q, want unignore", got)
	}
}

// The launcher cap predates search: with a filterable prompt a low cap hides
// conversations whose titles the user is actively typing. It must stay well
// above the handful that fits on screen.
func TestLauncherChatLimitLeavesRoomForSearch(t *testing.T) {
	if launcherChatLimit < 200 {
		t.Fatalf("launcherChatLimit = %d, too low to search a real history", launcherChatLimit)
	}
}

// Every discovered conversation should reach the menu, so searching finds the
// same set the CLI lists.
func TestCheckoutChatMenuCoversVisibleChats(t *testing.T) {
	a, err := New()
	if err != nil {
		t.Skip(err)
	}
	visible, err := a.visibleChats()
	if err != nil {
		t.Skip(err)
	}
	children, err := a.checkoutChatCommandChildren()
	if err != nil {
		t.Fatal(err)
	}
	want := len(visible)
	if want > launcherChatLimit {
		want = launcherChatLimit
	}
	if len(children) != want {
		t.Errorf("menu offered %d of %d conversations", len(children), want)
	}
}
