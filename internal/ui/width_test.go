package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// sized returns a launcher that has been told the terminal size, with the
// splash disabled so only the prompt and list are measured.
func sized(width int) launcherModel {
	m := newLauncherModel(Commands())
	m.splashPlaying = false
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 40})
	return next.(launcherModel)
}

func typeText(m launcherModel, text string) launcherModel {
	for _, r := range text {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(launcherModel)
	}
	return m
}

func overflowing(view string, width int) []string {
	var over []string
	for _, line := range strings.Split(view, "\n") {
		if lipgloss.Width(line) > width {
			over = append(over, line)
		}
	}
	return over
}

// The textarea draws padding and a cursor column around the text it is given,
// so a content width equal to the terminal renders wider than the terminal.
// The terminal then wraps it and typed text appears below the box.
func TestTypedTextStaysInsideTheTerminal(t *testing.T) {
	for _, width := range []int{60, 80, 100, 120} {
		m := typeText(sized(width), "ask sheep to start a new project in a specific harness called magpie")
		if over := overflowing(m.View(), width); len(over) > 0 {
			t.Errorf("width %d: %d line(s) exceed the terminal, first %q", width, len(over), over[0])
		}
	}
}

// The prompt must follow a resize; it was created at a fixed width and never
// resized, so any terminal that was not exactly that wide misrendered. The
// textarea reports its own inner width, which is smaller than what we set, so
// this checks that the width tracks the terminal rather than a fixed number.
func TestInputWidthFollowsTerminalWidth(t *testing.T) {
	narrow, wide := sized(80).input.Width(), sized(140).input.Width()
	if wide <= narrow {
		t.Errorf("input width did not grow with the terminal: %d at 80, %d at 140", narrow, wide)
	}
	if wide >= 140 {
		t.Errorf("input width %d leaves no room for its own padding at 140 columns", wide)
	}
}

func TestLauncherInputWidthLeavesRoomForChrome(t *testing.T) {
	if got := launcherInputWidth(80); got >= 80 {
		t.Errorf("launcherInputWidth(80) = %d, leaves no room for padding and cursor", got)
	}
	if got := launcherInputWidth(10); got < 20 {
		t.Errorf("launcherInputWidth(10) = %d, want a usable floor", got)
	}
	if got := launcherInputWidth(0); got != launcherInputWidth(defaultTerminalWidth) {
		t.Errorf("unknown width = %d, want the default", got)
	}
}

// The long keybinding hint is 78 columns and overflows a narrow terminal.
func TestFooterHintShrinksOnNarrowTerminals(t *testing.T) {
	if lipgloss.Width(footerHint(false, 60))+len(labelIndent) > 60 {
		t.Error("top-level hint overflows a 60-column terminal")
	}
	if lipgloss.Width(footerHint(true, 60))+len(labelIndent) > 60 {
		t.Error("submenu hint overflows a 60-column terminal")
	}
	if !strings.Contains(footerHint(false, 120), "Ctrl+J") {
		t.Error("wide terminal should get the full hint")
	}
}
