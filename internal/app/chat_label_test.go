package app

import (
	"testing"

	"github.com/arjuna-dev/sheep/internal/conversations"
)

// The chat list spans many projects, so each entry is qualified by its project
// shown ahead of the title in a lighter weight.
func TestChatProjectPrefixNamesTheProject(t *testing.T) {
	item := conversations.Decorated{Conversation: conversations.Conversation{
		Title: "Head-and-neck placeholder sizing strategy",
		Path:  "/Users/me/Documents/Faceoff",
	}}
	if got, want := chatProjectPrefix(item), "Faceoff"; got != want {
		t.Errorf("prefix = %q, want %q", got, want)
	}
}

// A fallback title already starts with the project, so it is not repeated.
func TestChatProjectPrefixAvoidsRepeatingProject(t *testing.T) {
	item := conversations.Decorated{Conversation: conversations.Conversation{
		Title: "pm-at-heydata: This is a scheduled\u2026",
		Path:  "/Users/me/projects/pm-at-heydata",
	}}
	if got := chatProjectPrefix(item); got != "" {
		t.Errorf("prefix = %q, want empty", got)
	}
}

// A conversation with no recorded directory shows its title alone.
func TestChatProjectPrefixWithoutPath(t *testing.T) {
	item := conversations.Decorated{Conversation: conversations.Conversation{Title: "Astra research"}}
	if got := chatProjectPrefix(item); got != "" {
		t.Errorf("prefix = %q, want empty", got)
	}
}
