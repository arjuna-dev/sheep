package app

import (
	"os"
	"path/filepath"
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

// A one-off run workspace is excluded from projects but its conversations
// still list, so the prefix says what the chat actually was instead of naming
// a directory that is really the first word of the prompt.
func TestChatProjectPrefixNamesOneOffChats(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "Documents", "Codex", "2026-09-29", "v")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	item := conversations.Decorated{Conversation: conversations.Conversation{
		Title: "Share skills across harnesses",
		Path:  dir,
	}}
	if got, want := chatProjectPrefix(item), "one-off chat"; got != want {
		t.Errorf("prefix = %q, want %q", got, want)
	}
}
