package ui

import (
	"fmt"
	"os"
	"strings"

	"github.com/arjuna-dev/sheep/internal/splash"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"time"
)

type Command struct {
	// Name is the human-readable command label shown in the launcher. Most
	// commands also use it as their executable command line.
	Name        string
	Description string
	Children    []Command
	// Insert puts text into the prompt instead of running a command, so a
	// suggestion can be edited before it is sent.
	Insert string
	// CommandLine keeps a stable, parser-safe command behind a friendly label.
	// It is useful when a display name contains spaces or is derived from a
	// project path.
	CommandLine string
	// Prefix is contextual qualification such as the project a conversation
	// belongs to. It renders in a lighter weight between PrefixAfter and the
	// rest of Name, so a chat reads as command, then context, then title.
	Prefix string
	// PrefixAfter is the leading part of Name that Prefix follows, typically
	// the command itself. Empty means Prefix leads the whole label.
	PrefixAfter string
	// Marker is a short status mark attached to the name itself, such as the
	// star on a pinned entry. It sits with the thing it describes rather than
	// in a column of its own.
	Marker string
}

type Result struct {
	Line string
	Exit bool
}

const visibleCommandLimit = 12

func Commands() []Command {
	return []Command{
		{Name: "/checkout project", Description: "Open a recent project with its last used harness"},
		{Name: "/checkout chat", Description: "Resume a recent conversation from any harness"},
		{Name: "/ask", Description: "What you can ask sheep in plain English", Children: AskSheepCommands()},
		{Name: "/schedule", Description: "Schedule commands and installed jobs", Children: ScheduleCommands()},
		{Name: "/create", Description: "Create an empty project in the current directory"},
		{Name: "/add-as-project", Description: "Track the current directory after confirmation"},
		{Name: "/project-settings", Description: "Manage per-project settings"},
		{Name: "/chat-settings", Description: "Pin, ignore or rename conversations"},
		{Name: "/settings", Description: "Show or change sheep settings", Children: SettingsCommands()},
		{Name: "/list", Description: "List tracked projects"},
		{Name: "/exit", Description: "Exit sheep"},
	}
}

func SettingsCommands() []Command {
	return []Command{
		{Name: "/settings harness", Description: "Print the configured agent harness"},
		{Name: "/settings harness pi", Description: "Use Pi for launcher input and checkout"},
		{Name: "/settings harness hermes", Description: "Use Hermes for launcher input and checkout"},
		{Name: "/settings harness codex", Description: "Use Codex for launcher input and checkout"},
		{Name: "/settings harness claude", Description: "Use Claude Code for launcher input and checkout"},
		{Name: "/settings provider codex", Description: "Compatibility alias for the Codex harness"},
		{Name: "/settings provider claude", Description: "Compatibility alias for the Claude harness"},
		{Name: "/settings codex-reasoning", Description: "Print the configured Codex reasoning mode"},
		{Name: "/settings codex-reasoning default", Description: "Use Codex default reasoning"},
		{Name: "/settings codex-reasoning no_reasoning", Description: "Use Codex no_reasoning mode with GPT-5.5"},
	}
}

func ScheduleCommands() []Command {
	create := Command{
		Name:        "Create new scheduled job",
		Description: "Guided setup for a recurring run",
		Children: []Command{
			{Name: "Choose Pi", Description: "Create a scheduled Pi run", CommandLine: "/schedule guided pi"},
			{Name: "Choose Hermes", Description: "Create a scheduled Hermes run", CommandLine: "/schedule guided hermes"},
			{Name: "Choose Codex", Description: "Create a scheduled Codex run", CommandLine: "/schedule guided codex"},
			{Name: "Choose Claude Code", Description: "Create a scheduled Claude Code run", CommandLine: "/schedule guided claude"},
		},
	}
	return []Command{
		create,
		{Name: "/schedule list", Description: "List installed scheduled jobs"},
		{Name: "/schedule status", Description: "Show launchctl status for a job"},
		{Name: "/schedule enable", Description: "Enable a scheduled job"},
		{Name: "/schedule disable", Description: "Disable a scheduled job"},
		{Name: "/schedule pause", Description: "Pause a scheduled job without removing it"},
		{Name: "/schedule resume", Description: "Resume a paused scheduled job"},
		{Name: "/schedule restart", Description: "Restart a scheduled job"},
		{Name: "/schedule run", Description: "Trigger a scheduled job immediately"},
		{Name: "/schedule remove", Description: "Remove a scheduled job"},
		{Name: "/schedule remove-all", Description: "Remove every installed scheduled job"},
		{Name: "/schedule prune-once", Description: "Clean up completed one-off job records"},
		{Name: "/schedule get-prompt", Description: "Print the stored prompt for an agent schedule"},
		{Name: "/schedule get-time", Description: "Print the stored time for a schedule"},
		{Name: "/schedule create", Description: "Create a scheduled run with command flags"},
		{Name: "/schedule pi", Description: "Schedule a Pi run"},
		{Name: "/schedule hermes", Description: "Schedule a Hermes run"},
		{Name: "/schedule codex", Description: "Schedule a Codex run"},
		{Name: "/schedule claude", Description: "Schedule a Claude Code run"},
		{Name: "/schedule edit", Description: "Edit an existing scheduled job, including provider"},
	}
}

type Launcher struct {
	commands []Command
}

func NewLauncher(commands []Command) *Launcher {
	return &Launcher{
		commands: commands,
	}
}

func (l *Launcher) Run() (Result, error) {
	if input := os.Getenv("SHEEP_LAUNCHER_INPUT"); input != "" {
		_ = os.Unsetenv("SHEEP_LAUNCHER_INPUT")
		return Result{Line: input, Exit: strings.EqualFold(strings.TrimSpace(input), "/exit")}, nil
	}
	model := newLauncherModel(l.commands)
	program := tea.NewProgram(model)
	result, err := program.Run()
	if err != nil {
		return Result{}, err
	}

	finalModel, ok := result.(launcherModel)
	if !ok {
		return Result{}, fmt.Errorf("unexpected launcher model type")
	}
	return Result{Line: finalModel.commandLine, Exit: finalModel.exit}, nil
}

type launcherModel struct {
	input        textarea.Model
	commands     []Command
	commandStack [][]Command
	breadcrumbs  []string
	filtered     []Command
	selected     int
	offset       int
	commandLine  string
	exit         bool

	// Splash animation state. The animation is decorative: it plays above a
	// fully interactive prompt and stops on its own, so input is never
	// blocked waiting for it.
	splashFrames  [][]string
	splashFrame   int
	splashPlaying bool
	splashHeight  int
	width         int
	height        int

	// Rotating placeholder state. The prompt is the least discoverable part
	// of the launcher, so it advertises a different capability each time.
	hints     []string
	hintIndex int
}

// minPromptLines is the room the prompt and command list need below the
// splash artwork before the animation is worth showing. It is a floor for the
// "is there space at all" check; the actual reservation is measured, because
// guessing it too low makes the whole view taller than the terminal. Without
// the alternate screen the terminal then scrolls to fit, which drags the
// prompt out of position and leaves typed text sitting in the scrollback.
const minPromptLines = 12

// Below this size the figure loses too much detail to be worth drawing.
const (
	minSplashRows = 16
	minSplashCols = 44
)

// splashTickMsg advances the startup animation by one frame.
type splashTickMsg struct{}

func splashTick() tea.Cmd {
	return tea.Tick(splash.FrameInterval, func(time.Time) tea.Msg {
		return splashTickMsg{}
	})
}

func newLauncherModel(commands []Command) launcherModel {
	ti := textarea.New()
	ti.Focus()
	hints := suggestionHints()
	// A different capability each launch: a fixed "Ask sheep..." never tells
	// anyone that schedules can be written in plain English.
	start := 0
	if len(hints) > 0 {
		start = int(time.Now().UnixNano()) % len(hints)
		if start < 0 {
			start += len(hints)
		}
	}
	ti.Placeholder = placeholderFor(hints, start, false, "")
	ti.CharLimit = 4000
	ti.SetWidth(launcherInputWidth(defaultTerminalWidth))
	ti.SetHeight(2)
	ti.ShowLineNumbers = false
	ti.Prompt = ""
	ti.FocusedStyle.Base = lipgloss.NewStyle().
		Background(lipgloss.Color("236")).
		Padding(0, 1)
	ti.BlurredStyle.Base = ti.FocusedStyle.Base
	ti.FocusedStyle.CursorLine = lipgloss.NewStyle()
	ti.BlurredStyle.CursorLine = lipgloss.NewStyle()
	ti.KeyMap.InsertNewline.SetKeys("ctrl+j")

	frames := splash.Frames()
	model := launcherModel{
		input:         ti,
		commands:      commands,
		splashFrames:  frames,
		splashPlaying: len(frames) > 0,
		splashHeight:  splash.Height(frames),
		hints:         hints,
		hintIndex:     start,
	}
	model.updateInputHeight()
	model.filtered = model.filterCommands("")
	return model
}

// popToTopLevel returns to the root menu, used when a suggestion is loaded so
// the prompt that receives it is the one that talks to the agent.
func (m *launcherModel) popToTopLevel() {
	for len(m.commandStack) > 0 {
		m.commands = m.commandStack[len(m.commandStack)-1]
		m.commandStack = m.commandStack[:len(m.commandStack)-1]
	}
	m.breadcrumbs = nil
	m.refreshPlaceholder(false)
}

// enterSubmenu descends into a row's children: the row name joins the
// breadcrumbs and the prompt starts filtering the child list fresh.
func (m *launcherModel) enterSubmenu(command Command) {
	m.breadcrumbs = append(m.breadcrumbs, command.Name)
	m.commandStack = append(m.commandStack, m.commands)
	m.commands = command.Children
	m.input.SetValue("")
	m.updateInputHeight()
	m.refreshPlaceholder(false)
	m.filtered = m.filterCommands("")
	m.selected = 0
}

// placeholderFor builds the prompt hint. At the top level the prompt talks to
// the agent, so it advertises a capability; inside a submenu the same box
// filters the list, and saying "Ask sheep" there would be a lie.
func placeholderFor(hints []string, index int, searching bool, noun string) string {
	if searching {
		if noun != "" {
			return "Search " + noun + "..."
		}
		return "Search anything..."
	}
	if len(hints) == 0 {
		return "Ask sheep..."
	}
	return "Ask sheep to " + hints[((index%len(hints))+len(hints))%len(hints)] + "..."
}

// searching reports whether the prompt is acting as a filter rather than as
// the agent's input, which is true anywhere below the top level.
func (m launcherModel) searching() bool {
	return len(m.commandStack) > 0
}

// searchNoun names what the current submenu holds, so the placeholder says
// "Search chats" rather than something generic.
func (m launcherModel) searchNoun() string {
	if len(m.breadcrumbs) == 0 {
		return ""
	}
	switch strings.TrimSpace(m.breadcrumbs[0]) {
	case "/checkout chat":
		return "chats"
	case "/checkout project":
		return "projects"
	case "/ask":
		return "what sheep can do"
	}
	return ""
}

// refreshPlaceholder keeps the hint in step with the current depth, advancing
// the rotation when returning to the top level so a session shows several.
func (m *launcherModel) refreshPlaceholder(advance bool) {
	if advance && len(m.hints) > 0 {
		m.hintIndex = (m.hintIndex + 1) % len(m.hints)
	}
	m.input.Placeholder = placeholderFor(m.hints, m.hintIndex, m.searching(), m.searchNoun())
}

func (m launcherModel) Init() tea.Cmd {
	if m.splashPlaying {
		// The prompt is already focused, so the animation and typing start
		// together rather than one after the other.
		return tea.Batch(textarea.Blink, splashTick())
	}
	return textarea.Blink
}

func (m launcherModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.SetWidth(launcherInputWidth(msg.Width))
		m.updateInputHeight()
		return m, nil
	case splashTickMsg:
		if !m.splashPlaying {
			return m, nil
		}
		m.splashFrame++
		// The loop ends back on the opening frame, which is the pose the
		// animation is meant to rest on.
		if m.splashFrame >= len(m.splashFrames) {
			m.splashFrame = 0
			m.splashPlaying = false
			return m, nil
		}
		return m, splashTick()
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			if len(m.breadcrumbs) > 0 {
				m.commands = m.commandStack[len(m.commandStack)-1]
				m.commandStack = m.commandStack[:len(m.commandStack)-1]
				m.breadcrumbs = m.breadcrumbs[:len(m.breadcrumbs)-1]
				m.input.SetValue("")
				m.updateInputHeight()
				// Back at the top level the prompt talks to the agent again,
				// and a fresh hint shows another capability.
				m.refreshPlaceholder(!m.searching())
				m.filtered = m.filterCommands("")
				m.selected = 0
				return m, nil
			}
			return m, tea.Quit
		case "backspace":
			if strings.TrimSpace(m.input.Value()) == "" && len(m.breadcrumbs) > 0 {
				m.commands = m.commandStack[len(m.commandStack)-1]
				m.commandStack = m.commandStack[:len(m.commandStack)-1]
				m.breadcrumbs = m.breadcrumbs[:len(m.breadcrumbs)-1]
				m.refreshPlaceholder(!m.searching())
				m.filtered = m.filterCommands("")
				m.selected = 0
				return m, nil
			}
		case "up":
			if m.selected > 0 {
				m.selected--
			}
			m.adjustOffset()
			return m, nil
		case "down":
			if m.selected < len(m.filtered)-1 {
				m.selected++
			}
			m.adjustOffset()
			return m, nil
		case "enter":
			line := strings.TrimSpace(m.input.Value())
			if strings.EqualFold(line, "/exit") {
				m.exit = true
				return m, tea.Quit
			}
			// Below the top level the prompt is a search box. Enter acts on
			// the highlighted row; it must never fall through to the agent,
			// which is the top level's job. Nothing matching leaves the
			// filter text in place for further editing.
			if m.searching() && !strings.HasPrefix(line, "/") {
				if len(m.filtered) == 0 || m.selected >= len(m.filtered) {
					return m, nil
				}
				chosen := m.filtered[m.selected]
				if insert := chosen.Insert; insert != "" {
					m.popToTopLevel()
					m.input.SetValue(insert)
					m.input.CursorEnd()
					m.updateInputHeight()
					m.filtered = m.filterCommands(insert)
					m.selected = 0
					return m, nil
				}
				if len(chosen.Children) > 0 {
					m.enterSubmenu(chosen)
					return m, nil
				}
				m.commandLine = commandLine(chosen)
				return m, tea.Quit
			}
			if line == "" && len(m.filtered) > 0 {
				// A suggestion is a starting point, not a command: it goes
				// into the prompt so the user can finish and edit it.
				if insert := m.filtered[m.selected].Insert; insert != "" {
					m.popToTopLevel()
					m.input.SetValue(insert)
					m.input.CursorEnd()
					m.updateInputHeight()
					m.filtered = m.filterCommands(insert)
					m.selected = 0
					return m, nil
				}
				if len(m.filtered[m.selected].Children) > 0 {
					m.enterSubmenu(m.filtered[m.selected])
					return m, nil
				}
				m.commandLine = commandLine(m.filtered[m.selected])
				return m, tea.Quit
			}
			if len(m.filtered) > 0 && m.selected < len(m.filtered) && strings.EqualFold(line, m.filtered[m.selected].Name) && len(m.filtered[m.selected].Children) > 0 {
				m.enterSubmenu(m.filtered[m.selected])
				return m, nil
			}
			if shouldAutocomplete(line, m.filtered, m.selected) {
				if len(m.filtered[m.selected].Children) > 0 {
					m.enterSubmenu(m.filtered[m.selected])
					return m, nil
				}
				m.input.SetValue(commandLine(m.filtered[m.selected]) + " ")
				m.updateInputHeight()
				m.filtered = m.filterCommands(m.input.Value())
				m.selected = 0
				return m, nil
			}
			m.commandLine = line
			return m, tea.Quit
		}
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.updateInputHeight()
	m.filtered = m.filterCommands(m.input.Value())
	if m.selected >= len(m.filtered) {
		m.selected = max(0, len(m.filtered)-1)
	}
	m.adjustOffset()
	return m, cmd
}

func (m *launcherModel) updateInputHeight() {
	m.input.SetHeight(launcherInputHeight(m.input.Value(), m.input.Width()))
}

// footerHint picks the longest keybinding hint that fits. The full sentence is
// 78 columns, so on a narrow terminal it wraps and pushes the layout around;
// the short forms keep the essential keys visible instead.
func footerHint(inSubmenu bool, terminalWidth int) string {
	if terminalWidth <= 0 {
		terminalWidth = defaultTerminalWidth
	}
	full, short := "Type to ask sheep. Use / for commands. Enter sends, Ctrl+J newline, Esc quits.", "Type to ask. / for commands. Esc quits."
	if inSubmenu {
		full, short = "Use arrows to move, Enter to select or run, Esc/Backspace to go back.", "Arrows move. Enter selects. Esc goes back."
	}
	// The rendered row carries the same two-space margin as every other line.
	if lipgloss.Width(full)+len(labelIndent) <= terminalWidth {
		return full
	}
	return short
}

// defaultTerminalWidth is what we assume until the first WindowSizeMsg lands.
const defaultTerminalWidth = 80

// inputChromeWidth is what the textarea draws around the text it is given: the
// two columns of horizontal padding on its base style plus the column it keeps
// for the cursor at the end of a full line. Setting the content width to the
// terminal width ignores this and every long line wraps, pushing typed text
// below the box.
const inputChromeWidth = 3

// launcherInputWidth converts a terminal width into the content width the
// textarea can use without its own decoration spilling past the edge.
func launcherInputWidth(terminalWidth int) int {
	if terminalWidth <= 0 {
		terminalWidth = defaultTerminalWidth
	}
	width := terminalWidth - inputChromeWidth
	// Keep a usable box on absurdly narrow terminals rather than a negative
	// width the textarea would reject.
	if width < 20 {
		width = 20
	}
	return width
}

func launcherInputRows(value string, width int) int {
	if width < 1 {
		width = 1
	}
	if value == "" {
		return 1
	}

	rows := 0
	for _, line := range strings.Split(value, "\n") {
		lineWidth := lipgloss.Width(line)
		if lineWidth == 0 {
			rows++
			continue
		}
		rows += (lineWidth + width - 1) / width
	}
	if rows < 1 {
		return 1
	}
	return rows
}

func launcherInputHeight(value string, width int) int {
	return max(2, launcherInputRows(value, width)+1)
}

func (m *launcherModel) adjustOffset() {
	if m.selected < m.offset {
		m.offset = m.selected
	}
	if m.selected >= m.offset+visibleCommandLimit {
		m.offset = m.selected - visibleCommandLimit + 1
	}
	maxOffset := max(0, len(m.filtered)-visibleCommandLimit)
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func shouldAutocomplete(line string, filtered []Command, selected int) bool {
	if len(filtered) == 0 || selected >= len(filtered) {
		return false
	}
	if !strings.HasPrefix(strings.TrimSpace(line), "/") {
		return false
	}
	if strings.Contains(line, " ") {
		return false
	}
	return strings.TrimSpace(line) != filtered[selected].Name
}

// splashView returns the current animation frame, scaled to whatever room the
// terminal has above the prompt. The artwork is 50x90; rather than hiding it
// on terminals smaller than that, it is sampled down to fit, and only dropped
// when the remaining space is too small for the figure to read at all.
func (m launcherModel) splashView(bodyLines int) []string {
	if len(m.splashFrames) == 0 || m.width == 0 {
		return nil
	}

	// Rows available to this block in total, including the blank separator
	// line appended below. Reserve what the prompt and list actually occupy
	// rather than an estimate.
	maxRows := m.splashHeight
	if m.height > 0 {
		maxRows = m.height - bodyLines
	}
	maxCols := m.width
	if maxRows-1 < minSplashRows || maxCols < minSplashCols {
		return nil
	}

	// One row of the budget goes to the separator, so the artwork itself gets
	// the rest. Without this the block returns one line more than it was
	// given and the whole view outgrows the terminal.
	artRows := maxRows - 1

	frame := splash.Scale(m.splashFrames[m.splashFrame], artRows, maxCols)

	// Every frame is padded to one fixed height so advancing frames never
	// shifts the prompt below.
	height := m.splashHeight
	if height > artRows {
		height = artRows
	}
	return append(splash.Pad(frame, m.width, height), "")
}

// renderedRows counts the terminal rows a set of view blocks occupies. Entries
// may themselves span several lines, so counting the slice is not enough.
func renderedRows(blocks []string) int {
	rows := 0
	for _, block := range blocks {
		rows += strings.Count(block, "\n") + 1
	}
	return rows
}

// labelIndent gives every row a margin so the list reads with some air rather
// than starting hard against the terminal edge.
const labelIndent = "  "

// renderCommandLabel styles a command label so the command and its title share
// one weight while contextual qualification recedes. Styling each segment
// separately keeps the muted prefix muted even on the selected row, which a
// single Render over the whole line would override.
func renderCommandLabel(command Command, nameStyle, mutedStyle lipgloss.Style) string {
	marker := command.Marker
	if command.Prefix == "" {
		// The mark belongs to the name, not the command that precedes it, so
		// it is inserted after the command word when there is one.
		if command.PrefixAfter != "" {
			if head, rest, found := strings.Cut(command.Name, command.PrefixAfter); found && head == "" {
				return labelIndent + nameStyle.Render(command.PrefixAfter) + " " + nameStyle.Render(marker+strings.TrimSpace(rest))
			}
		}
		return labelIndent + nameStyle.Render(marker+command.Name)
	}
	prefix := mutedStyle.Render(command.Prefix + ":")
	head, rest, found := strings.Cut(command.Name, command.PrefixAfter)
	if command.PrefixAfter == "" || !found || head != "" {
		// Without a usable split point the qualification leads the label.
		return labelIndent + prefix + " " + nameStyle.Render(marker+command.Name)
	}
	return labelIndent + nameStyle.Render(command.PrefixAfter) + " " + prefix + " " + nameStyle.Render(marker+strings.TrimSpace(rest))
}

func (m launcherModel) View() string {
	titleText := "sheep"
	if len(m.breadcrumbs) > 0 {
		titleText += " / " + strings.Join(m.breadcrumbs, " / ")
	}
	title := lipgloss.NewStyle().Bold(true).Render(titleText)
	hintText := footerHint(len(m.breadcrumbs) > 0, m.width)
	hint := lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(hintText)
	selectedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#2563EB")).Bold(true)
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))

	// The prompt and list are built first so the animation can be given the
	// rows that are genuinely left over. Sizing the art from an estimate made
	// the view taller than the terminal.
	body := []string{
		title,
		"",
		m.input.View(),
		"",
	}

	if m.hideCommands() {
		body = append(body, labelIndent+muted.Render("Press Enter to ask sheep. Ctrl+J adds a new line."))
	} else if len(m.filtered) == 0 {
		body = append(body, labelIndent+muted.Render("No matching commands"))
	} else {
		limit := min(len(m.filtered), visibleCommandLimit)
		start := min(m.offset, max(0, len(m.filtered)-limit))
		end := min(len(m.filtered), start+limit)
		if start > 0 {
			body = append(body, labelIndent+muted.Render(fmt.Sprintf("↑ %d more", start)))
		}
		for idx, command := range m.filtered[start:end] {
			absoluteIdx := start + idx
			nameStyle := lipgloss.NewStyle()
			if absoluteIdx == m.selected {
				nameStyle = selectedStyle
			}
			line := fmt.Sprintf("%s  %s", renderCommandLabel(command, nameStyle, muted), muted.Render(command.Description))
			body = append(body, line)
		}
		if end < len(m.filtered) {
			body = append(body, labelIndent+muted.Render(fmt.Sprintf("↓ %d more", len(m.filtered)-end)))
		}
	}

	body = append(body, "", hint)
	// Now that the body is known, give the animation only what is left. The
	// count must be of rendered rows, not slice entries: the prompt is a
	// multi-line block, so len(body) undercounts it and the art then claims
	// rows the prompt is already using.
	if art := m.splashView(renderedRows(body)); len(art) > 0 {
		body = append(art, body...)
	}

	return strings.Join(body, "\n")
}

func (m launcherModel) filterCommands(input string) []Command {
	query := strings.ToLower(strings.TrimSpace(input))
	if query == "" {
		return append([]Command(nil), m.commands...)
	}
	// Below the top level the prompt is a search box, so plain words filter
	// the list instead of being sent to the agent. Every term must match
	// somewhere in the row, which is what lets "heydata claude" narrow to one
	// harness inside one project.
	if m.searching() && !strings.HasPrefix(query, "/") {
		terms := strings.Fields(query)
		filtered := make([]Command, 0, len(m.commands))
		for _, command := range m.commands {
			if matchesAllTerms(command, terms) {
				filtered = append(filtered, command)
			}
		}
		return filtered
	}

	if !strings.HasPrefix(query, "/") {
		return nil
	}

	firstToken := strings.Fields(query)
	needle := query
	if len(firstToken) > 0 {
		needle = firstToken[0]
		if strings.HasPrefix(query, "/schedule ") && len(firstToken) >= 2 {
			needle = strings.Join(firstToken[:2], " ")
		}
	}

	filtered := make([]Command, 0, len(m.commands))
	for _, command := range m.commands {
		name := strings.ToLower(command.Name)
		commandLine := strings.ToLower(commandLine(command))
		desc := strings.ToLower(command.Description)
		if strings.Contains(name, needle) || strings.Contains(commandLine, needle) || strings.Contains(desc, query) {
			filtered = append(filtered, command)
		}
	}
	return filtered
}

// searchableText is everything a search term may match: the title, the muted
// project prefix, and the description, which carries the harness, the date and
// the path.
func searchableText(command Command) string {
	return strings.ToLower(strings.Join([]string{
		command.Name,
		command.Prefix,
		command.Description,
		commandLine(command),
	}, " "))
}

func matchesAllTerms(command Command, terms []string) bool {
	haystack := searchableText(command)
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func commandLine(command Command) string {
	if strings.TrimSpace(command.CommandLine) != "" {
		return command.CommandLine
	}
	return command.Name
}

// hideCommands reports whether the prompt's text means "talk to the agent"
// rather than "pick from the list", which is only true at the top level.
// Below the top level the same text is a search filter, so the list must stay
// visible while typing.
func (m launcherModel) hideCommands() bool {
	if m.searching() {
		return false
	}
	value := strings.TrimSpace(m.input.Value())
	return value != "" && !strings.HasPrefix(value, "/")
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
