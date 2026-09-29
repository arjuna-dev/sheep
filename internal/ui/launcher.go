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
	// Marker is a short status mark shown before everything else, such as the
	// star on a pinned entry. It leads the row so marks line up in a column
	// and can be scanned without reading the labels.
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
	return []Command{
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
		{Name: "/schedule create", Description: "Schedule a run via provider resolution"},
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
}

// minPromptLines is the room the prompt and command list need below the
// splash artwork before the animation is worth showing.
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
	ti.Placeholder = "Ask sheep..."
	ti.CharLimit = 4000
	ti.SetWidth(80)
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
	}
	model.updateInputHeight()
	model.filtered = model.filterCommands("")
	return model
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
			if line == "" && len(m.filtered) > 0 {
				if len(m.filtered[m.selected].Children) > 0 {
					m.breadcrumbs = append(m.breadcrumbs, m.filtered[m.selected].Name)
					m.commandStack = append(m.commandStack, m.commands)
					m.commands = m.filtered[m.selected].Children
					m.input.SetValue("")
					m.updateInputHeight()
					m.filtered = m.filterCommands("")
					m.selected = 0
					return m, nil
				}
				m.commandLine = commandLine(m.filtered[m.selected])
				return m, tea.Quit
			}
			if len(m.filtered) > 0 && m.selected < len(m.filtered) && strings.EqualFold(line, m.filtered[m.selected].Name) && len(m.filtered[m.selected].Children) > 0 {
				m.breadcrumbs = append(m.breadcrumbs, m.filtered[m.selected].Name)
				m.commandStack = append(m.commandStack, m.commands)
				m.commands = m.filtered[m.selected].Children
				m.input.SetValue("")
				m.updateInputHeight()
				m.filtered = m.filterCommands("")
				m.selected = 0
				return m, nil
			}
			if shouldAutocomplete(line, m.filtered, m.selected) {
				if len(m.filtered[m.selected].Children) > 0 {
					m.breadcrumbs = append(m.breadcrumbs, m.filtered[m.selected].Name)
					m.commandStack = append(m.commandStack, m.commands)
					m.commands = m.filtered[m.selected].Children
					m.input.SetValue("")
					m.updateInputHeight()
					m.filtered = m.filterCommands("")
					m.selected = 0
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
func (m launcherModel) splashView() []string {
	if len(m.splashFrames) == 0 || m.width == 0 {
		return nil
	}

	maxRows := m.splashHeight
	if m.height > 0 {
		maxRows = m.height - minPromptLines
	}
	maxCols := m.width
	if maxRows < minSplashRows || maxCols < minSplashCols {
		return nil
	}

	frame := splash.Scale(m.splashFrames[m.splashFrame], maxRows, maxCols)

	// Every frame is padded to one fixed height so advancing frames never
	// shifts the prompt below.
	height := m.splashHeight
	if height > maxRows {
		height = maxRows
	}
	return append(splash.Pad(frame, m.width, height), "")
}

// markerColumn is the width reserved for a row's status mark.
const markerColumn = "*"

// renderCommandLabel styles a command label so the command and its title share
// one weight while contextual qualification recedes. Styling each segment
// separately keeps the muted prefix muted even on the selected row, which a
// single Render over the whole line would override.
func renderCommandLabel(command Command, nameStyle, mutedStyle lipgloss.Style, reserveMarker bool) string {
	marker := ""
	switch {
	case command.Marker != "":
		marker = nameStyle.Render(command.Marker) + " "
	case reserveMarker:
		// Hold the column open so marked and unmarked rows start at the same
		// offset and the marks form a scannable column.
		marker = strings.Repeat(" ", lipgloss.Width(markerColumn)+1)
	}
	if command.Prefix == "" {
		return marker + nameStyle.Render(command.Name)
	}
	prefix := mutedStyle.Render(command.Prefix + ":")
	head, rest, found := strings.Cut(command.Name, command.PrefixAfter)
	if command.PrefixAfter == "" || !found || head != "" {
		// Without a usable split point the qualification leads the label.
		return marker + prefix + " " + nameStyle.Render(command.Name)
	}
	return marker + nameStyle.Render(command.PrefixAfter) + " " + prefix + " " + nameStyle.Render(strings.TrimSpace(rest))
}

func (m launcherModel) View() string {
	titleText := "sheep"
	if len(m.breadcrumbs) > 0 {
		titleText += " / " + strings.Join(m.breadcrumbs, " / ")
	}
	title := lipgloss.NewStyle().Bold(true).Render(titleText)
	hintText := "Type to ask sheep. Use / for commands. Enter sends, Ctrl+J newline, Esc quits."
	if len(m.breadcrumbs) > 0 {
		hintText = "Use arrows to move, Enter to select or run, Esc/Backspace to go back."
	}
	hint := lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(hintText)
	selectedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#2563EB")).Bold(true)
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))

	lines := []string{}
	// The animation sits above the prompt and occupies a fixed-height block,
	// so the input never jumps as frames advance.
	if art := m.splashView(); len(art) > 0 {
		lines = append(lines, art...)
	}
	lines = append(lines,
		title,
		"",
		m.input.View(),
		"",
	)

	if m.hideCommands() {
		lines = append(lines, muted.Render("Press Enter to ask sheep. Ctrl+J adds a new line."))
	} else if len(m.filtered) == 0 {
		lines = append(lines, muted.Render("No matching commands"))
	} else {
		// A marked row indents every row in the group, so the column is only
		// reserved when something in view actually carries a mark.
		reserveMarker := false
		for _, command := range m.filtered {
			if command.Marker != "" {
				reserveMarker = true
				break
			}
		}
		limit := min(len(m.filtered), visibleCommandLimit)
		start := min(m.offset, max(0, len(m.filtered)-limit))
		end := min(len(m.filtered), start+limit)
		if start > 0 {
			lines = append(lines, muted.Render(fmt.Sprintf("↑ %d more", start)))
		}
		for idx, command := range m.filtered[start:end] {
			absoluteIdx := start + idx
			nameStyle := lipgloss.NewStyle()
			if absoluteIdx == m.selected {
				nameStyle = selectedStyle
			}
			line := fmt.Sprintf("%s  %s", renderCommandLabel(command, nameStyle, muted, reserveMarker), muted.Render(command.Description))
			lines = append(lines, line)
		}
		if end < len(m.filtered) {
			lines = append(lines, muted.Render(fmt.Sprintf("↓ %d more", len(m.filtered)-end)))
		}
	}

	lines = append(lines, "", hint)
	return strings.Join(lines, "\n")
}

func (m launcherModel) filterCommands(input string) []Command {
	query := strings.ToLower(strings.TrimSpace(input))
	if query == "" {
		return append([]Command(nil), m.commands...)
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

func commandLine(command Command) string {
	if strings.TrimSpace(command.CommandLine) != "" {
		return command.CommandLine
	}
	return command.Name
}

func (m launcherModel) hideCommands() bool {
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
