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
	}, name, muted, false)

	if want := name.Render("/checkout chat") + " " + muted.Render("heydata:") + " " + name.Render("Head-and-neck placeholder"); got != want {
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
	}, name, muted, false)

	if !strings.Contains(got, muted.Render("heydata:")) {
		t.Errorf("selected row lost the muted prefix: %q", got)
	}
}

// A command with no qualification renders as a single styled label.
func TestRenderCommandLabelWithoutPrefix(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{Name: "/checkout chat Astra research"}, name, muted, false)
	if want := name.Render("/checkout chat Astra research"); got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

// Without a usable split point the qualification leads rather than being lost.
func TestRenderCommandLabelFallsBackToLeadingPrefix(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{Name: "something else", Prefix: "heydata", PrefixAfter: "/checkout chat"}, name, muted, false)
	if want := muted.Render("heydata:") + " " + name.Render("something else"); got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

// A pinned row is marked with a star ahead of everything else, so pins form a
// column that can be scanned without reading the labels.
func TestRenderCommandLabelLeadsWithMarker(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{
		Name:        "/checkout chat Some title",
		Prefix:      "heydata",
		PrefixAfter: "/checkout chat",
		Marker:      "*",
	}, name, muted, true)

	if want := name.Render("*") + " " + name.Render("/checkout chat") + " " + muted.Render("heydata:") + " " + name.Render("Some title"); got != want {
		t.Errorf("label =\n%q\nwant\n%q", got, want)
	}
}

// Unmarked rows indent by the marker width so they line up with marked ones.
func TestRenderCommandLabelReservesMarkerColumn(t *testing.T) {
	name, muted := styles()
	marked := renderCommandLabel(Command{Name: "/checkout project sheep", Marker: "*"}, name, muted, true)
	plain := renderCommandLabel(Command{Name: "/checkout project declaw"}, name, muted, true)

	if !strings.HasPrefix(plain, "  ") {
		t.Errorf("unmarked row should reserve the marker column: %q", plain)
	}
	if want := lipgloss.Width(marked) - lipgloss.Width(name.Render("sheep")); lipgloss.Width(plain)-lipgloss.Width(name.Render("declaw")) != want {
		t.Errorf("marked and unmarked rows should align: %q vs %q", marked, plain)
	}
}

// Nothing is reserved when no row in view carries a mark, so an unpinned list
// is not indented for a column it never uses.
func TestRenderCommandLabelWithoutReservation(t *testing.T) {
	name, muted := styles()
	got := renderCommandLabel(Command{Name: "/checkout project declaw"}, name, muted, false)
	if want := name.Render("/checkout project declaw"); got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}
