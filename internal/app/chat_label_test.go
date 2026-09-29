package app

import (
	"testing"

	"github.com/arjuna-dev/sheep/internal/conversations"
)

// The chat list spans many projects, so each entry names its project before
// its title.
func TestChatMenuLabelLeadsWithProject(t *testing.T) {
	item := conversations.Decorated{Conversation: conversations.Conversation{
		Title: "Head-and-neck placeholder sizing strategy",
		Path:  "/Users/me/Documents/Faceoff",
	}}
	if got, want := chatMenuLabel(item), "Faceoff / Head-and-neck placeholder sizing strategy"; got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

// A fallback title already starts with the project, so it is not repeated.
func TestChatMenuLabelAvoidsRepeatingProject(t *testing.T) {
	item := conversations.Decorated{Conversation: conversations.Conversation{
		Title: "pm-at-heydata: This is a scheduled…",
		Path:  "/Users/me/projects/pm-at-heydata",
	}}
	if got, want := chatMenuLabel(item), "pm-at-heydata: This is a scheduled…"; got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

// A conversation with no recorded directory shows its title alone.
func TestChatMenuLabelWithoutPath(t *testing.T) {
	item := conversations.Decorated{Conversation: conversations.Conversation{Title: "Astra research"}}
	if got, want := chatMenuLabel(item), "Astra research"; got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}
