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

// A terminal too small for a legible figure shows no animation rather than an
// unreadable smudge, and the prompt still renders.
func TestSplashHiddenOnTinyTerminal(t *testing.T) {
	model := newLauncherModel(Commands())
	if len(model.splashFrames) == 0 {
		t.Skip("no splash artwork embedded")
	}

	tiny, _ := model.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	if art := tiny.(launcherModel).splashView(promptBodyLines); art != nil {
		t.Errorf("tiny terminal rendered %d lines of art, want none", len(art))
	}
	if view := tiny.(launcherModel).View(); !strings.Contains(view, "sheep") {
		t.Error("prompt missing on tiny terminal")
	}
}

// The artwork is taller than many full-screen terminals, so a terminal that
// cannot fit it at full size must scale it down rather than hide it. Hiding
// was the old behaviour and it meant the animation never appeared at all.
func TestSplashScalesToFitTerminal(t *testing.T) {
	model := newLauncherModel(Commands())
	if len(model.splashFrames) == 0 {
		t.Skip("no splash artwork embedded")
	}

	// A common full-screen size: shorter than the 50-row artwork.
	sized, _ := model.Update(tea.WindowSizeMsg{Width: 200, Height: 50})
	art := sized.(launcherModel).splashView(promptBodyLines)
	if len(art) == 0 {
		t.Fatal("no art on a 200x50 terminal; the animation should scale to fit")
	}
	if len(art) > 50-minPromptLines+1 {
		t.Errorf("art height = %d, leaves too little room for the prompt", len(art))
	}

	// The prompt must survive alongside it.
	if view := sized.(launcherModel).View(); !strings.Contains(view, "sheep") {
		t.Error("prompt missing when the animation is shown")
	}
}

// Every frame occupies the same number of lines, so advancing frames never
// shifts the prompt below the animation.
func TestSplashFrameHeightIsStable(t *testing.T) {
	model := newLauncherModel(Commands())
	if len(model.splashFrames) == 0 {
		t.Skip("no splash artwork embedded")
	}
	sized, _ := model.Update(tea.WindowSizeMsg{Width: 200, Height: 50})
	current := sized.(launcherModel)

	want := len(current.splashView(promptBodyLines))
	for i := range current.splashFrames {
		current.splashFrame = i
		if got := len(current.splashView(promptBodyLines)); got != want {
			t.Fatalf("frame %d height = %d, want %d", i, got, want)
		}
	}
}

// promptBodyLines is what the prompt and command list occupy in the tests
// below; View measures this for real.
const promptBodyLines = 18
