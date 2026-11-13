package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
	"github.com/arjuna-dev/sheep/internal/conversations"
	"github.com/arjuna-dev/sheep/internal/ui"
)

// checkoutChat lists recent conversations and resumes one, optionally in a
// different harness than the one it started in.
//
// Same-harness resume uses the harness's native resume flag. Cross-harness
// checkout imports the readable transcript into a new native target session;
// the source conversation remains untouched and the two sessions stay separate.
func (a *App) checkoutChat(args []string) (string, error) {
	if len(args) == 0 {
		return a.listChats()
	}
	if len(args) > 3 {
		return "", errors.New("usage: sheep checkout chat <id> [continue|change-harness <harness>]")
	}

	decorated, err := a.visibleChats()
	if err != nil {
		return "", err
	}
	selected, err := selectChat(decorated, args[0])
	if err != nil {
		return "", err
	}

	targetHarness := selected.Harness
	crossHarness := false
	if len(args) >= 2 {
		switch strings.ToLower(strings.TrimSpace(args[1])) {
		case "continue":
		case "change-harness", "harness":
			if len(args) != 3 {
				return harnessListOutput("usage: sheep checkout chat <id> change-harness <harness>"), nil
			}
			requested, err := activity.NormalizeHarness(args[2])
			if err != nil {
				return "", err
			}
			if requested == "" {
				return "", errors.New("checkout harness must be one of " + strings.Join(activity.SupportedHarnesses(), ", "))
			}
			targetHarness = requested
			crossHarness = requested != selected.Harness
		default:
			return "", fmt.Errorf("unknown checkout chat action %q; use continue or change-harness", args[1])
		}
	}

	program, cmdArgs, err := a.chatCommand(selected, targetHarness, crossHarness)
	if err != nil {
		return "", err
	}
	if crossHarness {
		// The imported target session should be visible if the interactive
		// launcher returns to the chat list without restarting Sheep.
		a.cachedChats = nil
		a.cachedChatsErr = nil
	}
	if _, err := exec.LookPath(program); err != nil {
		return "", fmt.Errorf("%s command not found in PATH", program)
	}

	store, err := conversations.NewStore()
	if err != nil {
		return "", err
	}
	if err := store.RecordCheckout(selected.Key(), string(targetHarness), time.Now().UTC()); err != nil {
		return "", err
	}
	// Continuing a chat is also project activity, so the project list stays in
	// sync with what the user actually worked on.
	if selected.Path != "" {
		_ = a.projects.RecordActivityAtPath(selected.Path, string(targetHarness), time.Now().UTC(), "sheep checkout chat")
	}

	command := exec.Command(program, cmdArgs...)
	if selected.Path != "" {
		if info, err := os.Stat(selected.Path); err == nil && info.IsDir() {
			command.Dir = selected.Path
		}
	}
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Env = os.Environ()
	return "", command.Run()
}

// chatCommand resolves how to re-enter a conversation. Same-harness checkout
// resumes the original session. A cross-harness checkout creates and opens a
// separate native session in the target harness.
func (a *App) chatCommand(selected conversations.Decorated, targetHarness activity.Harness, crossHarness bool) (string, []string, error) {
	registry := conversations.DefaultRegistry()
	if !crossHarness {
		if reader, ok := registry.ReaderFor(selected.Harness); ok {
			if resumer, ok := reader.(conversations.Resumer); ok {
				program, args, err := resumer.ResumeCommand(selected.Conversation)
				if err == nil {
					return program, args, nil
				}
			}
		}
	}

	transcript, err := registry.Load(selected.Conversation)
	if err != nil {
		return "", nil, fmt.Errorf("could not read the conversation transcript: %w", err)
	}
	if len(transcript.Messages) == 0 {
		return "", nil, errors.New("the conversation has no readable messages to carry over")
	}
	if crossHarness {
		if _, _, err := activity.CommandForHarness(targetHarness, ""); err != nil {
			return "", nil, err
		}
		imported, err := conversations.ImportTranscript(transcript, targetHarness)
		if err != nil {
			return "", nil, fmt.Errorf("could not import the conversation into %s: %w", targetHarness, err)
		}
		reader, ok := registry.ReaderFor(targetHarness)
		if !ok {
			return "", nil, fmt.Errorf("no conversation adapter is registered for %s", targetHarness)
		}
		resumer, ok := reader.(conversations.Resumer)
		if !ok {
			return "", nil, fmt.Errorf("%s cannot resume the imported conversation by ID", targetHarness)
		}
		program, args, err := resumer.ResumeCommand(imported)
		if err != nil {
			return "", nil, fmt.Errorf("could not open the imported %s conversation: %w", targetHarness, err)
		}
		return program, args, nil
	}
	transcriptPath, err := conversations.WriteHandoffTranscript(transcript)
	if err != nil {
		return "", nil, fmt.Errorf("could not save the conversation transcript: %w", err)
	}
	prompt := conversations.HandoffPrompt(transcript, string(targetHarness), transcriptPath)
	reasoningMode, err := a.effectiveCodexReasoningMode()
	if err != nil {
		return "", nil, err
	}
	return agentCommand(string(targetHarness), prompt, reasoningMode)
}

// selectChat resolves a user-supplied reference: a 1-based list index, a full
// or partial session id, or a harness:id key.
func selectChat(decorated []conversations.Decorated, reference string) (conversations.Decorated, error) {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return conversations.Decorated{}, errors.New("a conversation id or list number is required")
	}
	if index, err := strconv.Atoi(reference); err == nil {
		if index < 1 || index > len(decorated) {
			return conversations.Decorated{}, fmt.Errorf("no conversation numbered %d; run sheep checkout chat to list them", index)
		}
		return decorated[index-1], nil
	}
	lowered := strings.ToLower(reference)
	var matches []conversations.Decorated
	for _, item := range decorated {
		if strings.ToLower(item.Key()) == lowered || strings.ToLower(item.ID) == lowered {
			return item, nil
		}
		if strings.HasPrefix(strings.ToLower(item.ID), lowered) {
			matches = append(matches, item)
		}
	}
	switch len(matches) {
	case 0:
		return conversations.Decorated{}, fmt.Errorf("no conversation matching %q", reference)
	case 1:
		return matches[0], nil
	default:
		return conversations.Decorated{}, fmt.Errorf("%q matches %d conversations; use a longer id", reference, len(matches))
	}
}

// chatListLimit bounds the default listing. Users with years of history do not
// want several hundred lines dumped into a terminal.
const chatListLimit = 30

func (a *App) allChats() ([]conversations.Decorated, error) {
	// Building the launcher asks for conversations more than once (checkout and
	// chat-settings), and discovery touches many files. Cache per process so
	// the scan happens at most once per invocation.
	if a.cachedChats != nil || a.cachedChatsErr != nil {
		return a.cachedChats, a.cachedChatsErr
	}
	registry := conversations.DefaultRegistry()
	// A failing adapter must not hide the harnesses that did load, so listing
	// errors are tolerated here and surfaced only when nothing was found.
	list, listErr := registry.List()
	store, err := conversations.NewStore()
	if err != nil {
		return nil, err
	}
	stored, err := store.All()
	if err != nil {
		return nil, err
	}
	decorated := conversations.Decorate(list, stored)
	if len(decorated) == 0 && listErr != nil {
		a.cachedChatsErr = listErr
		return nil, listErr
	}
	// An empty-but-successful scan is still a cacheable result; the sentinel
	// keeps it from being rescanned on the next call.
	if decorated == nil {
		decorated = []conversations.Decorated{}
	}
	a.cachedChats = decorated
	return decorated, nil
}

// invalidateChatCache drops the memoized discovery so the next menu build sees
// settings written during this process. The interactive launcher rebuilds its
// commands after every command, and a pin taken while it runs must show up
// immediately rather than at the next start.
func (a *App) invalidateChatCache() {
	a.cachedChats = nil
	a.cachedChatsErr = nil
}

func (a *App) visibleChats() ([]conversations.Decorated, error) {
	decorated, err := a.allChats()
	if err != nil {
		return nil, err
	}
	return conversations.Visible(decorated), nil
}

func (a *App) listChats() (string, error) {
	visible, err := a.visibleChats()
	if err != nil {
		return "", err
	}
	if len(visible) == 0 {
		return "no available conversations", nil
	}
	limit := len(visible)
	if limit > chatListLimit {
		limit = chatListLimit
	}
	lines := make([]string, 0, limit+1)
	for index, item := range visible[:limit] {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, formatChatLine(item)))
	}
	if len(visible) > limit {
		lines = append(lines, fmt.Sprintf("… and %d more", len(visible)-limit))
	}
	return strings.Join(lines, "\n"), nil
}

func formatChatLine(item conversations.Decorated) string {
	markers := ""
	if item.Settings.Pinned {
		markers += "* "
	}
	when := "never used"
	if !item.UpdatedAt.IsZero() {
		when = item.UpdatedAt.Local().Format("2006-01-02 15:04")
	}
	details := []string{displayHarness(string(item.Harness)), when}
	if item.Path != "" {
		details = append(details, item.Path)
	}
	if item.Compacted {
		details = append(details, "compacted")
	}
	return fmt.Sprintf("%s%s [%s] (%s)", markers, item.DisplayTitle(), shortChatID(item.ID), strings.Join(details, " - "))
}

// shortChatID trims a session UUID to a prefix that is still unambiguous in
// practice but readable in a list.
func shortChatID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// chatSettings implements `sheep chat-settings`, mirroring project-settings so
// conversations can be pinned, ignored and renamed the same way projects are.
func (a *App) chatSettings(args []string) (string, error) {
	if len(args) == 0 {
		return a.listAllChatSettings()
	}
	decorated, err := a.allChats()
	if err != nil {
		return "", err
	}
	selected, err := selectChat(decorated, args[0])
	if err != nil {
		return "", err
	}
	store, err := conversations.NewStore()
	if err != nil {
		return "", err
	}
	if len(args) == 1 {
		return formatChatSettings(selected), nil
	}

	action := strings.ToLower(strings.TrimSpace(args[1]))
	value := ""
	if len(args) >= 3 {
		value = strings.TrimSpace(strings.Join(args[2:], " "))
	}
	switch action {
	case "pin":
		on, err := parseToggle(value, true)
		if err != nil {
			return "", err
		}
		if _, err := store.SetPinned(selected.Key(), on); err != nil {
			return "", err
		}
		a.invalidateChatCache()
		return fmt.Sprintf("%s pin %s", selected.DisplayTitle(), toggleWord(on)), nil
	case "ignore":
		on, err := parseToggle(value, true)
		if err != nil {
			return "", err
		}
		if _, err := store.SetIgnored(selected.Key(), on); err != nil {
			return "", err
		}
		a.invalidateChatCache()
		return fmt.Sprintf("%s ignore %s", selected.DisplayTitle(), toggleWord(on)), nil
	case "give", "alias", "rename":
		alias := value
		if action == "give" {
			alias = strings.TrimSpace(strings.TrimPrefix(value, "alias"))
		}
		if alias == "" {
			return "", errors.New("usage: sheep chat-settings <id> alias <display name>")
		}
		if _, err := store.SetAlias(selected.Key(), alias); err != nil {
			return "", err
		}
		a.invalidateChatCache()
		return fmt.Sprintf("%s renamed to %s", shortChatID(selected.ID), alias), nil
	default:
		return "", fmt.Errorf("unknown chat setting %q; use pin, ignore or alias", args[1])
	}
}

func (a *App) listAllChatSettings() (string, error) {
	decorated, err := a.allChats()
	if err != nil {
		return "", err
	}
	if len(decorated) == 0 {
		return "no available conversations", nil
	}
	limit := len(decorated)
	if limit > chatListLimit {
		limit = chatListLimit
	}
	lines := make([]string, 0, limit)
	for index, item := range decorated[:limit] {
		state := ""
		if item.Settings.Ignored {
			state = " (ignored)"
		}
		lines = append(lines, fmt.Sprintf("%d. %s%s", index+1, formatChatLine(item), state))
	}
	if len(decorated) > limit {
		lines = append(lines, fmt.Sprintf("… and %d more", len(decorated)-limit))
	}
	return strings.Join(lines, "\n"), nil
}

func formatChatSettings(item conversations.Decorated) string {
	lines := []string{
		"title: " + item.DisplayTitle(),
		"id: " + item.ID,
		"harness: " + displayHarness(string(item.Harness)),
		"pinned: " + toggleWord(item.Settings.Pinned),
		"ignored: " + toggleWord(item.Settings.Ignored),
	}
	if item.Path != "" {
		lines = append(lines, "path: "+item.Path)
	}
	if item.Compacted {
		lines = append(lines, "compacted: on")
	}
	return strings.Join(lines, "\n")
}

func parseToggle(value string, defaultOn bool) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return defaultOn, nil
	case "on", "true", "yes":
		return true, nil
	case "off", "false", "no":
		return false, nil
	default:
		return false, fmt.Errorf("expected on or off, got %q", value)
	}
}

func toggleWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// launcherChatLimit bounds how many conversations the launcher offers. The cap
// exists because the menu was navigated only with arrow keys; now that the
// prompt searches the list, a low cap hides conversations the user is typing
// the title of. It stays generous rather than unbounded so building the menu
// cannot become the slow part of startup.
const launcherChatLimit = 500

// checkoutChatCommandChildren builds the `/checkout chat` submenu: one entry per
// recent conversation, each offering continue or change-harness.
func (a *App) checkoutChatCommandChildren() ([]ui.Command, error) {
	visible, err := a.visibleChats()
	if err != nil {
		return nil, err
	}
	if len(visible) > launcherChatLimit {
		visible = visible[:launcherChatLimit]
	}
	children := make([]ui.Command, 0, len(visible))
	for _, item := range visible {
		harness := displayHarness(string(item.Harness))
		// The command line uses the stable session id while the menu shows the
		// human title, so selecting an entry produces a reproducible command.
		displayPrefix := "/checkout chat " + item.DisplayTitle()
		commandPrefix := "/checkout chat " + item.ID
		children = append(children, ui.Command{
			Name:        displayPrefix,
			CommandLine: commandPrefix,
			// The project qualifies the title in a lighter weight instead of
			// competing with it for attention, and sits between the command
			// and the title rather than ahead of both.
			Prefix:      chatProjectPrefix(item),
			PrefixAfter: "/checkout chat",
			Marker:      chatPinMarker(item),
			Description: chatMenuDescription(item),
			// One action screen per conversation: resuming and curating it
			// are the same decision, so pin/ignore/alias sit alongside
			// continue rather than in a separate settings menu.
			Children: ui.OrderCheckoutActions(map[string]ui.Command{
				"continue": {Name: displayPrefix + " continue", CommandLine: commandPrefix + " continue", Description: "Continue with " + harness},
				"change-harness": {
					Name:        displayPrefix + " change-harness",
					CommandLine: commandPrefix + " change-harness",
					Description: "Import as a new native conversation in another harness",
					Children:    harnessCommandChildrenWithPrefixes(displayPrefix+" change-harness", commandPrefix+" change-harness", "Import into a new conversation"),
				},
				"pin":    {Name: displayPrefix + " " + chatPinWord(item), CommandLine: "/chat-settings " + item.ID + " pin " + chatPinValue(item), Description: chatPinDescription(item)},
				"ignore": {Name: displayPrefix + " " + chatIgnoreWord(item), CommandLine: "/chat-settings " + item.ID + " ignore " + chatIgnoreValue(item), Description: chatIgnoreDescription(item)},
				"alias":  {Name: displayPrefix + " alias", CommandLine: "/chat-settings " + item.ID + " alias ", Description: "Give the conversation a display name"},
			}),
		})
	}
	return children, nil
}

// chatSettingsCommandChildren builds the `/chat-settings` submenu with pin,
// ignore and alias actions per conversation.
func (a *App) chatSettingsCommandChildren() ([]ui.Command, error) {
	all, err := a.allChats()
	if err != nil {
		return nil, err
	}
	if len(all) > launcherChatLimit {
		all = all[:launcherChatLimit]
	}
	children := make([]ui.Command, 0, len(all))
	for _, item := range all {
		displayPrefix := "/chat-settings " + item.DisplayTitle()
		commandPrefix := "/chat-settings " + item.ID
		pinValue, pinDescription := chatPinValue(item), chatPinDescription(item)
		ignoreValue, ignoreDescription := chatIgnoreValue(item), chatIgnoreDescription(item)
		children = append(children, ui.Command{
			Name:        displayPrefix,
			CommandLine: commandPrefix,
			Description: chatMenuDescription(item),
			Children: []ui.Command{
				{Name: displayPrefix + " " + chatPinWord(item), CommandLine: commandPrefix + " pin " + pinValue, Description: pinDescription},
				{Name: displayPrefix + " " + chatIgnoreWord(item), CommandLine: commandPrefix + " ignore " + ignoreValue, Description: ignoreDescription},
				{Name: displayPrefix + " alias", CommandLine: commandPrefix + " alias ", Description: "Give the conversation a display name"},
			},
		})
	}
	return children, nil
}

// The pin and ignore entries are toggles: they offer the action that changes
// the current state, so the label matches what selecting it will do.
// chatPinWord labels the entry with the action it performs, so a pinned
// conversation offers "unpin" rather than a "pin" that silently toggles.
func chatPinWord(item conversations.Decorated) string {
	if item.Settings.Pinned {
		return "unpin"
	}
	return "pin"
}

func chatPinValue(item conversations.Decorated) string {
	if item.Settings.Pinned {
		return "off"
	}
	return "on"
}

func chatPinDescription(item conversations.Decorated) string {
	if item.Settings.Pinned {
		return "Unpin conversation from the top"
	}
	return "Pin conversation to the top"
}

// chatIgnoreWord labels the entry with the action it performs.
func chatIgnoreWord(item conversations.Decorated) string {
	if item.Settings.Ignored {
		return "unignore"
	}
	return "ignore"
}

func chatIgnoreValue(item conversations.Decorated) string {
	if item.Settings.Ignored {
		return "off"
	}
	return "on"
}

func chatIgnoreDescription(item conversations.Decorated) string {
	if item.Settings.Ignored {
		return "Show conversation in checkout"
	}
	return "Hide conversation from checkout"
}

// chatProjectPrefix is the project shown ahead of a conversation title. It is
// empty when the title already names the project, so the list never repeats it.
func chatProjectPrefix(item conversations.Decorated) string {
	// A one-off run workspace is not a project and its directory name is just
	// the first word of the prompt, so say what it actually was.
	if activity.IsOneOffWorkspacePath(item.Path) {
		return "one-off chat"
	}
	project := chatProjectName(item)
	if project == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(item.DisplayTitle()), strings.ToLower(project)+":") {
		return ""
	}
	return project
}

// chatProjectName is the directory the conversation ran in, which is the
// closest thing a chat has to a project name.
func chatProjectName(item conversations.Decorated) string {
	path := strings.TrimSpace(item.Path)
	if path == "" {
		return ""
	}
	base := filepath.Base(filepath.Clean(path))
	if base == "." || base == string(filepath.Separator) {
		return ""
	}
	return base
}

// chatPinMarker prefixes a pinned conversation with a star, matching projects
// and the chat listing rather than spending a word on it in the description.
func chatPinMarker(item conversations.Decorated) string {
	if item.Settings.Pinned {
		return "*"
	}
	return ""
}

func chatMenuDescription(item conversations.Decorated) string {
	parts := []string{displayHarness(string(item.Harness))}
	if !item.UpdatedAt.IsZero() {
		parts = append(parts, item.UpdatedAt.Local().Format("2006-01-02 15:04"))
	}
	if item.Path != "" {
		parts = append(parts, item.Path)
	}
	if item.Compacted {
		parts = append(parts, "compacted")
	}
	if item.Settings.Ignored {
		parts = append(parts, "ignored")
	}
	return strings.Join(parts, " - ")
}
