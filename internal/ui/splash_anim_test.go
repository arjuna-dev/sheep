package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// The animation must run exactly one loop and come to rest on the opening
// frame, which is the pose the artwork is designed to hold.
func TestSplashAnimationEndsOnFirstFrame(t *testing.T) {
	model := newLauncherModel(Commands())
	if !model.splashPlaying {
		t.Skip("no splash artwork embedded")
	}
	total := len(model.splashFrames)

	var current tea.Model = model
	ticks := 0
	for {
		next, cmd := current.(launcherModel).Update(splashTickMsg{})
		current = next
		ticks++
		if !next.(launcherModel).splashPlaying {
			if cmd != nil {
				t.Error("animation scheduled another tick after finishing")
			}
			break
		}
		if ticks > total*3 {
			t.Fatal("animation never finished")
		}
	}

	final := current.(launcherModel)
	if final.splashFrame != 0 {
		t.Errorf("resting frame = %d, want 0 (the opening frame)", final.splashFrame)
	}
	if ticks != total {
		t.Errorf("ticks = %d, want %d (exactly one loop)", ticks, total)
	}
}

// Typing must work while the animation is still running: the prompt is not
// gated on playback finishing.
func TestInputAcceptedDuringSplash(t *testing.T) {
	model := newLauncherModel(Commands())
	if !model.splashPlaying {
		t.Skip("no splash artwork embedded")
	}

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
	typed := next.(launcherModel)
	if !typed.splashPlaying {
		t.Error("typing stopped the animation; it should keep playing")
	}
	if got := typed.input.Value(); got != "h" {
		t.Errorf("input = %q, want %q while the animation plays", got, "h")
	}
}

// A terminal narrower than the artwork shows no animation rather than a
// wrapped mess, and the prompt still renders.
func TestSplashHiddenOnNarrowTerminal(t *testing.T) {
	model := newLauncherModel(Commands())
	if len(model.splashFrames) == 0 {
		t.Skip("no splash artwork embedded")
	}

	narrow, _ := model.Update(tea.WindowSizeMsg{Width: 40, Height: 30})
	if art := narrow.(launcherModel).splashView(); art != nil {
		t.Errorf("narrow terminal rendered %d lines of art, want none", len(art))
	}
	if view := narrow.(launcherModel).View(); !strings.Contains(view, "sheep") {
		t.Error("prompt missing on narrow terminal")
	}
}

// A terminal too short to fit the artwork above the prompt shows no animation:
// losing the prompt off the top of the screen is worse than losing decoration.
func TestSplashHiddenOnShortTerminal(t *testing.T) {
	model := newLauncherModel(Commands())
	if len(model.splashFrames) == 0 {
		t.Skip("no splash artwork embedded")
	}

	short, _ := model.Update(tea.WindowSizeMsg{Width: 200, Height: 30})
	if art := short.(launcherModel).splashView(); art != nil {
		t.Errorf("short terminal rendered %d lines of art, want none", len(art))
	}

	tall, _ := model.Update(tea.WindowSizeMsg{Width: 200, Height: 70})
	if art := tall.(launcherModel).splashView(); len(art) == 0 {
		t.Error("tall terminal rendered no art, want the animation")
	}
}
