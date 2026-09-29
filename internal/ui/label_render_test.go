package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func styles() (lipgloss.Style, lipgloss.Style) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#2563EB")).Bold(true),
		lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
}

// The command and the chat title carry the same weight while the project
// recedes between them, so a row reads as command, context, title.
func TestRenderCommandLabelStylesSegmentsSeparately(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{
		Name:        "/checkout chat Head-and-neck placeholder",
		Prefix:      "heydata",
		PrefixAfter: "/checkout chat",
	}, name, muted)

	if want := labelIndent + name.Render("/checkout chat") + " " + muted.Render("heydata:") + " " + name.Render("Head-and-neck placeholder"); got != want {
		t.Errorf("label =\n%q\nwant\n%q", got, want)
	}
}

// The muted prefix must survive on the selected row; rendering the whole line
// in the selected style would repaint it.
func TestRenderCommandLabelKeepsPrefixMutedWhenSelected(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{
		Name:        "/checkout chat Some title",
		Prefix:      "heydata",
		PrefixAfter: "/checkout chat",
	}, name, muted)

	if !strings.Contains(got, muted.Render("heydata:")) {
		t.Errorf("selected row lost the muted prefix: %q", got)
	}
}

// A command with no qualification renders as a single styled label.
func TestRenderCommandLabelWithoutPrefix(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{Name: "/checkout chat Astra research"}, name, muted)
	if want := labelIndent + name.Render("/checkout chat Astra research"); got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

// Without a usable split point the qualification leads rather than being lost.
func TestRenderCommandLabelFallsBackToLeadingPrefix(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{Name: "something else", Prefix: "heydata", PrefixAfter: "/checkout chat"}, name, muted)
	if want := labelIndent + muted.Render("heydata:") + " " + name.Render("something else"); got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

// The star marks the chat itself, so it sits against the title rather than
// in a column of its own.
func TestRenderCommandLabelMarksTheName(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{
		Name:        "/checkout chat Some title",
		Prefix:      "heydata",
		PrefixAfter: "/checkout chat",
		Marker:      "*",
	}, name, muted)

	if want := labelIndent + name.Render("/checkout chat") + " " + muted.Render("heydata:") + " " + name.Render("*Some title"); got != want {
		t.Errorf("label =\n%q\nwant\n%q", got, want)
	}
}

// An unqualified entry marks its name too, after the command word.
func TestRenderCommandLabelMarksNameWithoutPrefix(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{
		Name:        "/checkout project sheep",
		PrefixAfter: "/checkout project",
		Marker:      "*",
	}, name, muted)

	if want := labelIndent + name.Render("/checkout project") + " " + name.Render("*sheep"); got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}
