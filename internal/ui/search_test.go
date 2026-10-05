package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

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

// Typing plain words in a submenu is a filter, so the list must stay visible
// instead of being swapped for the top-level ask-sheep hint.
func TestSubmenuTypingKeepsFilteredListVisible(t *testing.T) {
	m := submenu(searchRows, "/checkout chat")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("placeholder")})
	m = updated.(launcherModel)
	if m.hideCommands() {
		t.Fatal("typing in a submenu hid the list it is filtering")
	}
	if len(m.filtered) != 1 {
		t.Fatalf("filtered rows = %d, want 1", len(m.filtered))
	}
	if view := m.View(); !strings.Contains(view, "Head-and-neck placeholder sizing") {
		t.Fatalf("view does not show the filtered row:\n%s", view)
	}
}

// Enter in a submenu acts on the highlighted row: a chat row opens its action
// screen instead of letting the search text reach the agent.
func TestSubmenuEnterWithFilterSelectsHighlightedRow(t *testing.T) {
	rows := []Command{{
		Name:        "/checkout chat Head-and-neck placeholder sizing",
		Description: "claude - 2026-09-29 14:09",
		Children: []Command{
			{Name: "/checkout chat Head-and-neck placeholder sizing continue", Description: "Continue with claude"},
		},
	}}
	m := submenu(rows, "/checkout chat")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("placeholder")})
	m = updated.(launcherModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(launcherModel)
	if len(m.breadcrumbs) != 2 {
		t.Fatalf("breadcrumbs = %v, want the action screen", m.breadcrumbs)
	}
	if m.commandLine != "" {
		t.Fatalf("command line = %q, want nothing sent to the agent", m.commandLine)
	}
}

// A leaf row found by the filter runs on Enter.
func TestSubmenuEnterWithFilterRunsLeafRow(t *testing.T) {
	rows := []Command{
		{Name: "/schedule run demo", CommandLine: "/schedule run demo", Description: "codex recurring"},
	}
	m := submenu(rows, "/schedule")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("demo")})
	m = updated.(launcherModel)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(launcherModel)
	if got, want := m.commandLine, "/schedule run demo"; got != want {
		t.Fatalf("command line = %q, want %q", got, want)
	}
	if cmd == nil {
		t.Fatal("running a leaf row should quit the launcher")
	}
}

// With nothing matching, Enter must neither run anything nor send the filter
// text to the agent; the search simply stays open.
func TestSubmenuEnterWithNoMatchesKeepsSearching(t *testing.T) {
	m := submenu(searchRows, "/checkout chat")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("zzz-no-match")})
	m = updated.(launcherModel)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(launcherModel)
	if cmd != nil || m.commandLine != "" {
		t.Fatalf("no-match Enter quit with command line %q", m.commandLine)
	}
}

// The Ask sheep menu is a submenu too: Enter on a filtered suggestion loads
// the prompt at the top level for editing.
func TestAskMenuEnterWithFilterInsertsPrompt(t *testing.T) {
	m := submenu(AskSheepCommands(), "/ask")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("schedule work")})
	m = updated.(launcherModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(launcherModel)
	if len(m.breadcrumbs) != 0 {
		t.Fatalf("breadcrumbs = %v, want back at the top level", m.breadcrumbs)
	}
	var want string
	for _, suggestion := range Suggestions() {
		if suggestion.Hint == "schedule work in plain English" {
			want = suggestion.Prompt
		}
	}
	if got := m.input.Value(); got != want {
		t.Fatalf("inserted prompt = %q, want %q", got, want)
	}
}

// Top-level plain text is still the agent's input: Enter hands it to ask
// sheep, which is what the search changes must not break.
func TestTopLevelEnterStillSendsPlainTextToAgent(t *testing.T) {
	m := newLauncherModel(Commands())
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("start a project")})
	m = updated.(launcherModel)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(launcherModel)
	if got, want := m.commandLine, "start a project"; got != want {
		t.Fatalf("command line = %q, want %q", got, want)
	}
}
