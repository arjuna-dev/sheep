package ui

import "testing"

func submenu(commands []Command, crumb string) launcherModel {
	m := newLauncherModel([]Command{{Name: crumb, Children: commands}})
	m.commandStack = append(m.commandStack, m.commands)
	m.commands = commands
	m.breadcrumbs = []string{crumb}
	return m
}

var searchRows = []Command{
	{Name: "/checkout chat Head-and-neck placeholder sizing", Prefix: "Faceoff", Description: "claude - 2026-09-29 14:09 - /Users/me/Faceoff"},
	{Name: "/checkout chat Share skills across harnesses", Prefix: "one-off chat", Description: "codex - 2026-09-29 12:00 - /Users/me/Codex"},
	{Name: "/checkout chat HeyData Agent improvements", Prefix: "heyDataAgent", Description: "claude - 2026-09-28 10:00 - /Users/me/heydata"},
}

// Below the top level the prompt filters instead of talking to the agent, so
// plain words must narrow the list rather than being treated as a question.
func TestSubmenuSearchMatchesPlainText(t *testing.T) {
	m := submenu(searchRows, "/checkout chat")
	if got := m.filterCommands("placeholder"); len(got) != 1 {
		t.Fatalf("title search returned %d rows, want 1", len(got))
	}
}

// Every term must match, which is what lets a harness and a date be combined.
func TestSubmenuSearchRequiresAllTerms(t *testing.T) {
	m := submenu(searchRows, "/checkout chat")
	got := m.filterCommands("claude 2026-09-29")
	if len(got) != 1 {
		t.Fatalf("combined search returned %d rows, want 1", len(got))
	}
	if got[0].Prefix != "Faceoff" {
		t.Errorf("matched %q, want the Faceoff row", got[0].Prefix)
	}
}

// The project prefix is rendered separately from the title, so it has to be
// searched explicitly or filtering by project would silently fail.
func TestSubmenuSearchMatchesProjectPrefix(t *testing.T) {
	m := submenu(searchRows, "/checkout chat")
	if got := m.filterCommands("heydataagent"); len(got) != 1 {
		t.Fatalf("prefix search returned %d rows, want 1", len(got))
	}
}

// At the top level the same box is the agent's input: plain words must not be
// mistaken for a filter, or Ask sheep would stop working.
func TestTopLevelPlainTextIsNotASearch(t *testing.T) {
	m := newLauncherModel(Commands())
	if got := m.filterCommands("start a project"); len(got) != 0 {
		t.Fatalf("top-level plain text filtered %d rows, want 0", len(got))
	}
}

// The prompt has to say what it does in each place.
func TestPlaceholderFollowsContext(t *testing.T) {
	hints := []string{"do a thing"}
	if got := placeholderFor(hints, 0, false, ""); got != "Ask sheep to do a thing..." {
		t.Errorf("top placeholder = %q", got)
	}
	if got := placeholderFor(hints, 0, true, "chats"); got != "Search chats..." {
		t.Errorf("search placeholder = %q", got)
	}
	if got := placeholderFor(nil, 0, false, ""); got != "Ask sheep..." {
		t.Errorf("empty-hint placeholder = %q", got)
	}
}

// Every suggestion must carry a prompt, or the Ask sheep menu offers a row
// that does nothing when selected.
func TestSuggestionsAreComplete(t *testing.T) {
	all := Suggestions()
	if len(all) < 5 {
		t.Fatalf("only %d suggestions", len(all))
	}
	for _, suggestion := range all {
		if suggestion.Hint == "" || suggestion.Prompt == "" || suggestion.Description == "" {
			t.Errorf("incomplete suggestion: %+v", suggestion)
		}
	}
	for _, command := range AskSheepCommands() {
		if command.Insert == "" {
			t.Errorf("Ask sheep entry %q has no prompt to insert", command.Name)
		}
	}
}
