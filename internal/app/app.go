package app

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
	"github.com/arjuna-dev/sheep/internal/agentworkspace"
	"github.com/arjuna-dev/sheep/internal/conversations"
	"github.com/arjuna-dev/sheep/internal/paths"
	"github.com/arjuna-dev/sheep/internal/projects"
	"github.com/arjuna-dev/sheep/internal/scheduler"
	"github.com/arjuna-dev/sheep/internal/settings"
	"github.com/arjuna-dev/sheep/internal/ui"
)

type App struct {
	projects       *projects.Manager
	schedule       *scheduler.Manager
	settings       *settings.Manager
	activityDetect *activity.Detector

	// cachedChats memoizes conversation discovery for the lifetime of one
	// invocation. Scanning harness stores is the slowest thing sheep does and
	// the launcher needs the list more than once.
	cachedChats    []conversations.Decorated
	cachedChatsErr error

	// The launcher refreshes activity off the critical path; these guard the
	// single background scan per invocation.
	refreshOnce sync.Once
	refreshDone chan struct{}
}

func New() (*App, error) {
	projectManager, err := projects.NewManager()
	if err != nil {
		return nil, err
	}
	settingsManager, err := settings.NewManager()
	if err != nil {
		return nil, err
	}
	scheduleManager, err := scheduler.NewManager(projectManager, settingsManager)
	if err != nil {
		return nil, err
	}

	application := &App{
		projects:       projectManager,
		schedule:       scheduleManager,
		settings:       settingsManager,
		activityDetect: activity.DefaultDetector(),
	}
	return application, nil
}

func (a *App) Run(args []string) int {
	if len(args) == 0 {
		return a.runInteractive()
	}

	output, err := a.execute(args)
	if output != "" {
		fmt.Fprintln(os.Stdout, output)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func (a *App) runInteractive() int {
	// The launcher can be scripted through SHEEP_LAUNCHER_INPUT and
	// SHEEP_LAUNCHER_ONCE. Scripted runs keep the foreground agent invocation
	// so their output stays capturable; interactively a question opens its
	// own terminal window and the launcher session stays alive underneath.
	scriptedLauncher := os.Getenv("SHEEP_LAUNCHER_INPUT") != "" || os.Getenv("SHEEP_LAUNCHER_ONCE") != ""
	for {
		commands, err := a.interactiveCommands()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}

		launcher := ui.NewLauncher(commands)
		result, err := launcher.Run()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		line := strings.TrimSpace(result.Line)
		if result.Exit || line == "" || strings.EqualFold(line, "/exit") {
			return 0
		}
		if !strings.HasPrefix(line, "/") {
			// A live question gets its own terminal window so the launcher
			// session survives; a failed handoff must not kill sheep either.
			if !scriptedLauncher {
				if err := a.askSheepInNewTerminal(line); err != nil {
					fmt.Fprintln(os.Stderr, err)
				} else {
					fmt.Fprintln(os.Stdout, "opened the agent in a new terminal window; this launcher stays open")
				}
				fmt.Fprintln(os.Stdout)
				continue
			}
			output, err := a.aiAgent([]string{line})
			if output != "" {
				fmt.Fprintln(os.Stdout, output)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			return 0
		}
		fields, err := parseCommandLine(line)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if len(fields) == 0 {
			return 0
		}
		fields[0] = strings.TrimPrefix(fields[0], "/")

		if fields[0] == "create" && (len(fields) == 1 || len(fields) >= 2 && len(fields) <= 3 && !strings.HasPrefix(fields[1], "-")) {
			currentDirectory, err := os.Getwd()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			projectName := filepath.Base(filepath.Clean(currentDirectory))
			createArgs := []string{"create", projectName, "--path", currentDirectory}
			if len(fields) >= 2 {
				projectName = fields[1]
				createArgs[1] = projectName
			}
			if len(fields) == 3 {
				createArgs = append(createArgs, "--harness", fields[2])
			} else if len(fields) == 1 {
				defaultHarness, err := a.settings.DefaultHarness()
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					return 1
				}
				createArgs = append(createArgs, "--harness", defaultHarness)
			}
			fields = createArgs
		}

		// "add-as-project" is the launcher-facing name for "track"; the
		// original stays a working alias for existing agent scripts.
		if fields[0] == "add-as-project" {
			fields[0] = "track"
		}

		if fields[0] == "track" && len(fields) <= 2 {
			accepted, err := confirmCurrentDirectoryTracking()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			if !accepted {
				fmt.Fprintln(os.Stdout, "aborted")
				if os.Getenv("SHEEP_LAUNCHER_ONCE") != "" {
					return 0
				}
				continue
			}
			currentDirectory, err := os.Getwd()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			projectName := filepath.Base(filepath.Clean(currentDirectory))
			if len(fields) == 2 && strings.TrimSpace(fields[1]) != "" {
				projectName = fields[1]
			}
			fields = []string{"track", projectName, "--path", currentDirectory}
		}

		if fields[0] == "project-settings" && len(fields) == 4 && strings.EqualFold(fields[2], "give") && strings.EqualFold(fields[3], "alias") {
			alias, err := readInteractiveValue("give alias: ")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			fields = append(fields, alias)
		}

		output, err := a.execute(fields)
		if output != "" {
			fmt.Fprintln(os.Stdout, output)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			if shouldExitAfterInteractiveCommand(fields) {
				return 1
			}
		}
		if err == nil && len(fields) > 0 && fields[0] == "create" {
			projectName := createdProjectName(output)
			if projectName == "" {
				fmt.Fprintln(os.Stderr, "created project but could not determine its name for checkout")
				return 1
			}
			if _, err := a.checkout([]string{projectName, "continue"}); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			return 0
		}
		if shouldExitAfterInteractiveCommand(fields) {
			return 0
		}
		if os.Getenv("SHEEP_LAUNCHER_ONCE") != "" {
			return 0
		}
		fmt.Fprintln(os.Stdout)
	}
}

func shouldExitAfterInteractiveCommand(fields []string) bool {
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "checkout":
		return true
	}
	return false
}

func createdProjectName(output string) string {
	firstLine := strings.TrimSpace(strings.SplitN(output, "\n", 2)[0])
	parts := strings.Fields(firstLine)
	if len(parts) == 2 && parts[0] == "created" {
		return parts[1]
	}
	return ""
}

func confirmCurrentDirectoryTracking() (bool, error) {
	fmt.Fprint(os.Stdout, "track this directory? Y/n ")
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		return false, err
	}
	answer := strings.TrimSpace(strings.ToLower(line))
	return answer == "" || answer == "y" || answer == "yes", nil
}

func readInteractiveValue(prompt string) (string, error) {
	fmt.Fprint(os.Stdout, prompt)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func parseCommandLine(line string) ([]string, error) {
	if strings.TrimSpace(line) == "" {
		return nil, nil
	}

	var args []string
	var current strings.Builder
	inQuote := rune(0)
	escaped := false

	flush := func() {
		if current.Len() == 0 {
			return
		}
		args = append(args, current.String())
		current.Reset()
	}

	for _, r := range line {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case inQuote != 0:
			if r == inQuote {
				inQuote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '"' || r == '\'':
			inQuote = r
		case r == ' ' || r == '\t':
			flush()
		default:
			current.WriteRune(r)
		}
	}

	if escaped {
		current.WriteRune('\\')
	}
	if inQuote != 0 {
		return nil, fmt.Errorf("unterminated quote in command input")
	}
	flush()
	return args, nil
}

func (a *App) execute(args []string) (string, error) {
	if len(args) == 0 {
		return a.help(), nil
	}

	switch args[0] {
	case "help", "--help", "-h":
		return a.help(), nil
	case "create":
		return a.projects.Create(args[1:])
	case "track", "add-as-project":
		return a.projects.Track(args[1:])
	case "checkout":
		return a.checkout(args[1:])
	case "terminal":
		return a.terminal(args[1:])
	case "project-settings":
		return a.projects.Settings(args[1:])
	case "chat-settings":
		return a.chatSettings(args[1:])
	case "project":
		return a.projectCommand(args[1:])
	case "ai-agent":
		return a.aiAgent(args[1:])
	case "ask":
		return a.ask(args[1:])
	case "settings", "config":
		return a.settingsCommand(args[1:])
	case "list":
		if err := a.refreshActivity(); err != nil {
			return "", err
		}
		return a.projects.List(args[1:])
	case "path":
		return a.projects.Path(args[1:])
	case "remove":
		return a.projects.Remove(args[1:])
	case "schedule":
		if len(args) > 1 && strings.EqualFold(args[1], "guided") {
			return a.guidedSchedule(args[2:])
		}
		return a.schedule.Execute(args[1:])
	default:
		return "", fmt.Errorf("unknown command %q\n\n%s", args[0], a.help())
	}
}

func (a *App) projectCommand(args []string) (string, error) {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		return "usage: sheep project-settings <name> harness [pi|hermes|codex|claude|inherit]\n       sheep project-settings <name> give alias <display name>\n       sheep project-settings <name> pin [on|off]\n       sheep project-settings <name> ignore [on|off]\n       sheep project-settings <name> path\n       sheep project-settings <name> remove\n\nManage per-project harness, display-name, pin, ignore, and filesystem settings.", nil
	}
	switch args[0] {
	case "settings":
		return a.projects.Settings(args[1:])
	default:
		return "", fmt.Errorf("unknown project subcommand %q\n\nusage: sheep project-settings <name> harness [pi|hermes|codex|claude|inherit]", args[0])
	}
}

func (a *App) aiAgent(args []string) (string, error) {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		return "usage: sheep ai-agent [prompt]\n\nOpen the configured agent provider in sheep's embedded management-agent workspace. If prompt is provided, it is passed to the agent as the starting task. When a question is typed into the interactive launcher instead, the same agent opens in a new terminal window so the launcher stays alive.", nil
	}
	program, cmdArgs, workspace, err := a.agentInvocation(strings.TrimSpace(strings.Join(args, " ")))
	if err != nil {
		return "", err
	}
	cmd := exec.Command(program, cmdArgs...)
	cmd.Dir = workspace
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	return "", cmd.Run()
}

// agentInvocation resolves the configured default agent for a question: the
// program to run, its arguments, and the management-agent workspace it must
// run in. Shared by the foreground ai-agent command and the launcher's
// new-window ask.
func (a *App) agentInvocation(prompt string) (string, []string, string, error) {
	workspace, err := sheepAgentWorkspace()
	if err != nil {
		return "", nil, "", err
	}
	if err := agentworkspace.Ensure(workspace); err != nil {
		return "", nil, "", err
	}
	provider, err := a.settings.DefaultProvider()
	if err != nil {
		return "", nil, "", err
	}
	codexReasoningMode, err := a.effectiveCodexReasoningMode()
	if err != nil {
		return "", nil, "", err
	}
	program, cmdArgs, err := agentCommand(provider, prompt, codexReasoningMode)
	if err != nil {
		return "", nil, "", err
	}
	resolved, err := exec.LookPath(program)
	if err != nil {
		return "", nil, "", fmt.Errorf("%s command not found in PATH", program)
	}
	// Resolve to an absolute path: a fresh terminal window does not inherit
	// this shell's PATH, and the scheduled terminal scripts rely on the same
	// guarantee for the binaries they launch.
	if !filepath.IsAbs(resolved) {
		if abs, absErr := filepath.Abs(resolved); absErr == nil {
			resolved = abs
		}
	}
	return resolved, cmdArgs, workspace, nil
}

// openAskChatTerminal hands a prepared ask-sheep script to the configured
// terminal application. It is a variable so tests can capture the handoff
// instead of opening a real window.
var openAskChatTerminal = scheduler.OpenInTerminal

// askSheepInNewTerminal opens the configured agent on the question in a fresh
// window of the scheduled terminal application. The window owns the agent
// session, so the launcher that asked the question keeps running.
func (a *App) askSheepInNewTerminal(prompt string) error {
	program, cmdArgs, workspace, err := a.agentInvocation(prompt)
	if err != nil {
		return err
	}
	supportDir, err := paths.SupportDir()
	if err != nil {
		return err
	}
	runsDir := filepath.Join(supportDir, "runs")
	if err := os.MkdirAll(runsDir, 0o755); err != nil {
		return err
	}
	runDir, err := os.MkdirTemp(runsDir, "ask-")
	if err != nil {
		return err
	}
	scriptPath := filepath.Join(runDir, "ask-"+filepath.Base(program)+".command")
	script := scheduler.AskAgentTerminalScript(program, cmdArgs, workspace)
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		return err
	}
	terminal, err := a.settings.DefaultTerminal()
	if err != nil {
		return err
	}
	return openAskChatTerminal(terminal, scriptPath)
}

func sheepAgentWorkspace() (string, error) {
	return paths.AgentWorkspaceDir()
}

// startBackgroundRefresh kicks off a scan without blocking the caller. Results
// land in the registry for the next launch; the current one stays responsive.
func (a *App) startBackgroundRefresh() {
	a.refreshOnce.Do(func() {
		a.refreshDone = make(chan struct{})
		go func() {
			defer close(a.refreshDone)
			_ = a.refreshActivity()
		}()
	})
}

// awaitBackgroundRefresh blocks until an in-flight scan finishes, for commands
// that must not miss activity written moments ago.
func (a *App) awaitBackgroundRefresh() {
	if a.refreshDone == nil {
		return
	}
	<-a.refreshDone
}

func (a *App) refreshActivity() error {
	if a.activityDetect == nil {
		a.activityDetect = activity.DefaultDetector()
	}
	records, err := a.activityDetect.Discover()
	if mergeErr := a.projects.MergeActivities(records); mergeErr != nil {
		return mergeErr
	}
	if err != nil {
		// A source can be unavailable while other adapters still provide useful
		// activity. The detector returns partial results, so keep the CLI useful.
		return nil
	}
	return nil
}

func (a *App) settingsCommand(args []string) (string, error) {
	if len(args) == 0 {
		provider, err := a.settings.DefaultProvider()
		if err != nil {
			return "", err
		}
		codexReasoningMode, err := a.settings.CodexReasoningMode()
		if err != nil {
			return "", err
		}
		codexUI, err := a.settings.DefaultCodexUI()
		if err != nil {
			return "", err
		}
		claudeUI, err := a.settings.DefaultClaudeUI()
		if err != nil {
			return "", err
		}
		terminal, err := a.settings.DefaultTerminal()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("default harness: %s\ndefault provider: %s\ncodex reasoning mode: %s\ndefault codex ui: %s\ndefault claude ui: %s\ndefault terminal: %s\nsettings: %s", provider, provider, codexReasoningMode, codexUI, claudeUI, terminal, a.settings.Path()), nil
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		return "usage: sheep settings harness [pi|hermes|codex|claude]\n       sheep settings provider [pi|hermes|codex|claude]\n       sheep settings codex-reasoning [default|no_reasoning]\n       sheep settings terminal [terminal|ghostty]\n\nChoose the default agent harness and scheduled terminal. The provider spelling remains available as a compatibility alias.", nil
	}
	switch args[0] {
	case "harness", "provider":
		if len(args) == 1 {
			provider, err := a.settings.DefaultProvider()
			if err != nil {
				return "", err
			}
			return provider, nil
		}
		if len(args) != 2 {
			return "", errors.New("usage: sheep settings harness [pi|hermes|codex|claude]")
		}
		if err := a.settings.SetDefaultProvider(args[1]); err != nil {
			return "", err
		}
		provider, err := a.settings.DefaultProvider()
		if err != nil {
			return "", err
		}
		if args[0] == "harness" {
			return fmt.Sprintf("default harness: %s", provider), nil
		}
		return fmt.Sprintf("default provider: %s", provider), nil
	case "codex-reasoning", "reasoning":
		if len(args) == 1 {
			mode, err := a.settings.CodexReasoningMode()
			if err != nil {
				return "", err
			}
			return mode, nil
		}
		if len(args) != 2 {
			return "", errors.New("usage: sheep settings codex-reasoning [default|no_reasoning]")
		}
		if err := a.settings.SetCodexReasoningMode(args[1]); err != nil {
			return "", err
		}
		mode, err := a.settings.CodexReasoningMode()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("codex reasoning mode: %s", mode), nil
	case "codex-ui":
		if len(args) == 1 {
			ui, err := a.settings.DefaultCodexUI()
			if err != nil {
				return "", err
			}
			return ui, nil
		}
		if len(args) != 2 {
			return "", errors.New("usage: sheep settings codex-ui [app-server|codex]")
		}
		if err := a.settings.SetDefaultCodexUI(args[1]); err != nil {
			return "", err
		}
		ui, err := a.settings.DefaultCodexUI()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("default codex ui: %s", ui), nil
	case "claude-ui":
		if len(args) == 1 {
			ui, err := a.settings.DefaultClaudeUI()
			if err != nil {
				return "", err
			}
			return ui, nil
		}
		if len(args) != 2 {
			return "", errors.New("usage: sheep settings claude-ui [claude|print]")
		}
		if err := a.settings.SetDefaultClaudeUI(args[1]); err != nil {
			return "", err
		}
		ui, err := a.settings.DefaultClaudeUI()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("default claude ui: %s", ui), nil
	case "terminal":
		if len(args) == 1 {
			terminal, err := a.settings.DefaultTerminal()
			if err != nil {
				return "", err
			}
			return terminal, nil
		}
		if len(args) != 2 {
			return "", errors.New("usage: sheep settings terminal [terminal|ghostty]")
		}
		if err := a.settings.SetDefaultTerminal(args[1]); err != nil {
			return "", err
		}
		terminal, err := a.settings.DefaultTerminal()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("default terminal: %s", terminal), nil
	default:
		return "", fmt.Errorf("unknown settings key %q\n\nusage: sheep settings harness [pi|hermes|codex|claude]\n       sheep settings provider [pi|hermes|codex|claude]\n       sheep settings codex-reasoning [default|no_reasoning]\n       sheep settings terminal [terminal|ghostty]", args[0])
	}
}

func (a *App) interactiveCommands() ([]ui.Command, error) {
	// The launcher paints from the registry as it stands and refreshes in the
	// background: a full harness scan takes long enough to be felt on every
	// keystroke-to-menu, and the stored list is already correct for everything
	// except activity that landed since the last run.
	a.startBackgroundRefresh()
	commands := ui.Commands()

	projectSettingsProjects, err := a.projects.RecentProjects()
	if err != nil {
		return nil, err
	}
	recentProjects, err := a.projects.CheckoutProjects()
	if err != nil {
		return nil, err
	}

	jobs, err := a.schedule.Jobs()
	if err != nil {
		return nil, err
	}
	scheduleChildren := ui.ScheduleCommands()
	for _, job := range jobs {
		scheduleChildren = append(scheduleChildren, ui.Command{
			Name:        job.Name,
			Description: fmt.Sprintf("%s %s", job.Type, job.Config.Kind),
			Children: []ui.Command{
				{Name: "/schedule run " + job.Name, Description: "Trigger job immediately"},
				{Name: "/schedule status " + job.Name, Description: "Show launchctl status"},
				{Name: "/schedule enable " + job.Name, Description: "Enable scheduled job"},
				{Name: "/schedule disable " + job.Name, Description: "Disable scheduled job"},
				{Name: "/schedule pause " + job.Name, Description: "Pause scheduled job"},
				{Name: "/schedule resume " + job.Name, Description: "Resume paused job"},
				{Name: "/schedule restart " + job.Name, Description: "Restart scheduled job"},
				{Name: "/schedule get-prompt " + job.Name, Description: "Print stored prompt"},
				{Name: "/schedule get-time " + job.Name, Description: "Print stored time"},
				{Name: "/schedule remove " + job.Name, Description: "Remove scheduled job"},
			},
		})
	}
	jobChildren := make([]ui.Command, 0, len(jobs))
	for _, job := range jobs {
		jobChildren = append(jobChildren, ui.Command{
			Name:        job.Name,
			Description: fmt.Sprintf("%s %s", job.Type, job.Config.Kind),
		})
	}
	scheduleJobActions := map[string]string{
		"/schedule status":     "status",
		"/schedule enable":     "enable",
		"/schedule disable":    "disable",
		"/schedule pause":      "pause",
		"/schedule resume":     "resume",
		"/schedule restart":    "restart",
		"/schedule run":        "run",
		"/schedule remove":     "remove",
		"/schedule get-prompt": "get-prompt",
		"/schedule get-time":   "get-time",
	}
	for idx := range scheduleChildren {
		action, ok := scheduleJobActions[scheduleChildren[idx].Name]
		if !ok {
			continue
		}
		scheduleChildren[idx].Children = scheduleJobCommandChildren(action, jobChildren)
		if len(jobChildren) == 0 {
			scheduleChildren[idx].Description = "No installed jobs"
		}
	}

	for idx := range commands {
		switch commands[idx].Name {
		case "/create":
			commands[idx].Children = createCommandChildren()
		case "/add-as-project":
			commands[idx].Children = trackCommandChildren()
		case "/checkout project":
			defaultHarness, err := a.settings.DefaultHarness()
			if err != nil {
				return nil, err
			}
			commands[idx].Children = checkoutCommandChildren(recentProjects, defaultHarness)
			if len(recentProjects) == 0 {
				commands[idx].Description = "No discovered projects"
			}
		case "/checkout chat":
			// Chat discovery reads several on-disk stores, so a failure there
			// must degrade to an empty list rather than break the launcher.
			chatChildren, chatErr := a.checkoutChatCommandChildren()
			if chatErr != nil {
				commands[idx].Description = "Conversations unavailable: " + chatErr.Error()
				break
			}
			commands[idx].Children = chatChildren
			if len(chatChildren) == 0 {
				commands[idx].Description = "No discovered conversations"
			}
		case "/project-settings":
			defaultHarness, err := a.settings.DefaultHarness()
			if err != nil {
				return nil, err
			}
			commands[idx].Children = projectSettingsCommandChildren(projectSettingsProjects, defaultHarness)
			if len(projectSettingsProjects) == 0 {
				commands[idx].Description = "No discovered projects"
			}
		case "/chat-settings":
			chatSettingsChildren, err := a.chatSettingsCommandChildren()
			if err != nil {
				commands[idx].Description = "Conversations unavailable: " + err.Error()
				break
			}
			commands[idx].Children = chatSettingsChildren
			if len(chatSettingsChildren) == 0 {
				commands[idx].Description = "No discovered conversations"
			}
		case "/schedule":
			commands[idx].Children = scheduleChildren
		}
	}

	return commands, nil
}

func currentDirectoryName() (string, string) {
	directory, err := os.Getwd()
	if err != nil {
		return "project", ""
	}
	directory = filepath.Clean(directory)
	name := filepath.Base(directory)
	if name == "." || name == string(filepath.Separator) || strings.TrimSpace(name) == "" {
		name = "project"
	}
	return projects.SanitizeName(name), directory
}

func createCommandChildren() []ui.Command {
	name, directory := currentDirectoryName()
	if name == "" {
		name = "project"
	}
	return []ui.Command{{
		Name:        "/create " + name,
		Description: "Create an empty project in " + directory,
		Children:    harnessCommandChildren("/create "+name, "Choose a harness"),
	}}
}

func trackCommandChildren() []ui.Command {
	name, directory := currentDirectoryName()
	if name == "" {
		name = "project"
	}
	return []ui.Command{{
		Name:        "/track " + name,
		Description: "Track " + directory,
	}}
}

func projectCommandChildren(action string, projectList []ui.Command) []ui.Command {
	children := make([]ui.Command, 0, len(projectList))
	for _, project := range projectList {
		children = append(children, ui.Command{
			Name:        "/" + action + " " + project.Name,
			Description: project.Description,
		})
	}
	return children
}

func checkoutCommandChildren(projectList []projects.Project, fallback string) []ui.Command {
	children := make([]ui.Command, 0, len(projectList))
	for _, project := range projectList {
		harness := lastProjectHarness(project, fallback)
		lastUsed := "never used"
		if !project.LastActivityAt.IsZero() {
			lastUsed = project.LastActivityAt.Local().Format("2006-01-02 15:04") + " via " + displayHarness(harness)
		}
		displayPrefix := "/checkout project " + project.DisplayName()
		commandPrefix := "/checkout project " + project.Name
		children = append(children, ui.Command{
			Name:        displayPrefix,
			CommandLine: commandPrefix,
			Marker:      projectPinMarker(project),
			PrefixAfter: "/checkout project",
			Description: fmt.Sprintf("%s%s — %s", lastUsed, projectStatusSuffix(project), project.Path),
			// One action screen per project, mirroring the chat menu: pin,
			// ignore and alias are reachable where the project is chosen.
			Children: ui.OrderCheckoutActions(map[string]ui.Command{
				"continue": {Name: displayPrefix + " continue", CommandLine: commandPrefix + " continue", Description: "Continue with " + displayHarness(harness)},
				"change-harness": {
					Name:        displayPrefix + " change-harness",
					CommandLine: commandPrefix + " change-harness",
					Description: "Change harness",
					Children:    harnessCommandChildrenWithPrefixes(displayPrefix+" change-harness", commandPrefix+" change-harness", "Choose a harness"),
				},
				"pin":    {Name: displayPrefix + " " + projectPinWord(project), CommandLine: "/project-settings " + project.Name + " pin " + projectPinValue(project), Description: projectPinDescription(project)},
				"ignore": {Name: displayPrefix + " " + projectIgnoreWord(project), CommandLine: "/project-settings " + project.Name + " ignore " + projectIgnoreValue(project), Description: projectIgnoreDescription(project)},
				"alias":  {Name: displayPrefix + " alias", CommandLine: "/project-settings " + project.Name + " give alias", Description: "Give the project a display name"},
			}),
		})
	}
	return children
}

// Pin and ignore are toggles: each offers the action that changes the current
// state, so the menu label matches the effect of selecting it.
// projectPinWord labels the entry with the action it performs, so a pinned
// project offers "unpin" rather than a "pin" that silently toggles.
func projectPinWord(project projects.Project) string {
	if project.Pinned {
		return "unpin"
	}
	return "pin"
}

func projectPinValue(project projects.Project) string {
	if project.Pinned {
		return "off"
	}
	return "on"
}

func projectPinDescription(project projects.Project) string {
	if project.Pinned {
		return "Unpin project from the top"
	}
	return "Pin project to the top"
}

// projectIgnoreWord labels the entry with the action it performs.
func projectIgnoreWord(project projects.Project) string {
	if project.Ignored {
		return "unignore"
	}
	return "ignore"
}

func projectIgnoreValue(project projects.Project) string {
	if project.Ignored {
		return "off"
	}
	return "on"
}

func projectIgnoreDescription(project projects.Project) string {
	if project.Ignored {
		return "Include project in checkout"
	}
	return "Ignore project in checkout"
}

func projectSettingsCommandChildren(projects []projects.Project, fallback string) []ui.Command {
	children := make([]ui.Command, 0, len(projects))
	for _, project := range projects {
		harness := effectiveProjectHarness(project, fallback)
		displayPrefix := "/project-settings " + project.DisplayName()
		commandPrefix := "/project-settings " + project.Name
		lastUsed := "never used"
		if !project.LastActivityAt.IsZero() {
			lastUsed = project.LastActivityAt.Local().Format("2006-01-02 15:04")
		}
		settingsDescription := fmt.Sprintf("%s (last used %s via %s%s)", project.Path, lastUsed, displayHarness(harness), projectStatusSuffix(project))
		if project.DisplayName() != project.Name {
			settingsDescription += "; canonical: " + project.Name
		}
		pinValue, pinDescription := projectPinValue(project), projectPinDescription(project)
		ignoreValue, ignoreDescription := projectIgnoreValue(project), projectIgnoreDescription(project)
		children = append(children, ui.Command{
			Name:        displayPrefix,
			CommandLine: commandPrefix,
			Description: settingsDescription,
			Children: []ui.Command{
				{Name: displayPrefix + " path", CommandLine: commandPrefix + " path", Description: "Show the canonical filesystem path"},
				{Name: displayPrefix + " harness", CommandLine: commandPrefix + " harness", Description: "Choose the default harness", Children: harnessCommandChildrenWithPrefixes(displayPrefix+" harness", commandPrefix+" harness", "Choose a harness")},
				{Name: displayPrefix + " give alias", CommandLine: commandPrefix + " give alias", Description: "Set a custom display name"},
				{Name: displayPrefix + " " + projectPinWord(project), CommandLine: commandPrefix + " pin " + pinValue, Description: pinDescription},
				{Name: displayPrefix + " " + projectIgnoreWord(project), CommandLine: commandPrefix + " ignore " + ignoreValue, Description: ignoreDescription},
				{Name: displayPrefix + " remove", CommandLine: commandPrefix + " remove", Description: "Remove or untrack this project"},
			},
		})
	}
	return children
}

func harnessCommandChildren(prefix, description string) []ui.Command {
	return harnessCommandChildrenWithPrefixes(prefix, prefix, description)
}

func harnessCommandChildrenWithPrefixes(displayPrefix, commandPrefix, description string) []ui.Command {
	harnesses := activity.SupportedHarnessValues()
	children := make([]ui.Command, 0, len(harnesses))
	for _, harness := range harnesses {
		status := "not installed"
		if activity.IsInstalled(harness) {
			status = "installed"
		}
		children = append(children, ui.Command{
			Name:        displayPrefix + " " + string(harness),
			CommandLine: commandPrefix + " " + string(harness),
			Description: fmt.Sprintf("%s (%s)", description, status),
		})
	}
	return children
}

// projectPinMarker prefixes a pinned project with a star. The mark sits where
// the eye already is, so pinning reads at a glance instead of costing a word
// in the description.
func projectPinMarker(project projects.Project) string {
	if project.Pinned {
		return "*"
	}
	return ""
}

func projectStatusSuffix(project projects.Project) string {
	var statuses []string
	if project.Ignored {
		statuses = append(statuses, "ignored")
	}
	if len(statuses) == 0 {
		return ""
	}
	return "; " + strings.Join(statuses, ", ")
}

func effectiveProjectHarness(project projects.Project, fallback string) string {
	for _, value := range []string{project.Harness, project.LastHarness, project.Provider, fallback} {
		if strings.TrimSpace(value) != "" {
			return strings.ToLower(strings.TrimSpace(value))
		}
	}
	return fallback
}

func lastProjectHarness(project projects.Project, fallback string) string {
	for _, value := range []string{project.LastHarness, project.Harness, project.Provider, fallback} {
		if strings.TrimSpace(value) != "" {
			return strings.ToLower(strings.TrimSpace(value))
		}
	}
	return fallback
}

func displayHarness(value string) string {
	if strings.TrimSpace(value) == "" {
		return "inherit"
	}
	return value
}

func scheduleJobCommandChildren(action string, jobs []ui.Command) []ui.Command {
	children := make([]ui.Command, 0, len(jobs))
	for _, job := range jobs {
		children = append(children, ui.Command{
			Name:        "/schedule " + action + " " + job.Name,
			Description: job.Description,
		})
	}
	return children
}

// checkout dispatches the two checkout modes. `sheep checkout project` and
// `sheep checkout chat` are the supported forms; a bare project name is still
// accepted as a deprecated alias so existing agent scripts keep working.
func (a *App) checkout(args []string) (string, error) {
	if len(args) == 0 {
		return a.checkoutOverview()
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "project", "projects":
		return a.checkoutProject(args[1:])
	case "chat", "chats", "conversation", "conversations":
		return a.checkoutChat(args[1:])
	default:
		// Deprecated: `sheep checkout <name>` without the `project` keyword.
		return a.checkoutProject(args)
	}
}

// checkoutOverview is shown for a bare `sheep checkout`, pointing at the two
// concrete modes rather than silently defaulting to one of them.
func (a *App) checkoutOverview() (string, error) {
	return strings.TrimSpace(`
usage: sheep checkout project [<name> [continue|change-harness <harness>]]
       sheep checkout chat [<id> [continue|change-harness <harness>]]

  project   Open a tracked project with its last used harness.
  chat      Resume it here, or import a separate native conversation into another harness.`), nil
}

func (a *App) checkoutProject(args []string) (string, error) {
	if len(args) == 0 {
		if err := a.refreshActivity(); err != nil {
			return "", err
		}
		recent, err := a.projects.CheckoutProjects()
		if err != nil {
			return "", err
		}
		defaultHarness, err := a.settings.DefaultHarness()
		if err != nil {
			return "", err
		}
		if len(recent) == 0 {
			return "no available projects", nil
		}
		lines := make([]string, 0, len(recent))
		for index, project := range recent {
			harness := lastProjectHarness(project, defaultHarness)
			lastUsed := "never used"
			if !project.LastActivityAt.IsZero() {
				lastUsed = project.LastActivityAt.Local().Format("2006-01-02 15:04") + " via " + displayHarness(harness)
			}
			lines = append(lines, fmt.Sprintf("%d. %s - %s (%s)", index+1, project.DisplayName(), project.Path, lastUsed))
		}
		return strings.Join(lines, "\n"), nil
	}
	if len(args) > 3 {
		return "", fmt.Errorf("usage: sheep checkout <project> [continue|change-harness <harness>]")
	}
	// Opening a project acts on the result, so wait for any background scan
	// rather than resolving against a stale registry.
	a.awaitBackgroundRefresh()
	if err := a.refreshActivity(); err != nil {
		return "", err
	}
	project, err := a.projects.Get(args[0])
	if err != nil {
		return "", err
	}
	if project.Ignored {
		return "", fmt.Errorf("project %s is ignored; use sheep project-settings %s ignore off to include it", project.DisplayName(), project.Name)
	}
	harness, err := a.settings.DefaultHarness()
	if err != nil {
		return "", err
	}
	harness = lastProjectHarness(project, harness)
	harnessChanged := false
	if len(args) >= 2 {
		switch strings.ToLower(strings.TrimSpace(args[1])) {
		case "continue":
		case "change-harness", "harness":
			if len(args) != 3 {
				return harnessListOutput("usage: sheep checkout <project> change-harness <harness>"), nil
			}
			selected, err := activity.NormalizeHarness(args[2])
			if err != nil {
				return "", err
			}
			if selected == "" {
				return "", errors.New("checkout harness must be pi, hermes, codex, or claude")
			}
			project, err = a.projects.SetHarness(project.Name, string(selected))
			if err != nil {
				return "", err
			}
			harness = string(selected)
			harnessChanged = true
		default:
			return "", fmt.Errorf("unknown checkout action %q; use continue or change-harness", args[1])
		}
	}
	selectedHarness, err := activity.NormalizeHarness(harness)
	if err != nil {
		return "", err
	}
	if selectedHarness == "" {
		return "", errors.New("no checkout harness selected")
	}
	if harnessChanged {
		project.Harness = string(selectedHarness)
	}
	reasoningMode, err := a.effectiveCodexReasoningMode()
	if err != nil {
		return "", err
	}
	program, cmdArgs, err := agentCommand(string(selectedHarness), "", reasoningMode)
	if err != nil {
		return "", err
	}
	if _, err := exec.LookPath(program); err != nil {
		return "", fmt.Errorf("%s command not found in PATH", program)
	}
	if err := a.projects.RecordActivity(project.Name, string(selectedHarness), time.Now().UTC(), "sheep checkout"); err != nil {
		return "", err
	}

	cmd := exec.Command(program, cmdArgs...)
	cmd.Dir = project.Path
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	return "", cmd.Run()
}

func harnessListOutput(prefix string) string {
	lines := []string{prefix}
	for _, harness := range activity.SupportedHarnesses() {
		status := "not installed"
		if activity.IsInstalled(activity.Harness(harness)) {
			status = "installed"
		}
		lines = append(lines, fmt.Sprintf("  %s (%s)", harness, status))
	}
	return strings.Join(lines, "\n")
}

func agentCommand(provider, prompt, codexReasoningMode string) (string, []string, error) {
	harness, err := activity.NormalizeHarness(provider)
	if err != nil {
		return "", nil, err
	}
	prompt = strings.TrimSpace(prompt)
	switch harness {
	case activity.Codex:
		args := codexFullPermissionArgs(codexReasoningMode)
		if prompt != "" {
			args = append(args, prompt)
		}
		return "codex", args, nil
	case activity.Claude:
		args := []string{"--dangerously-skip-permissions", "--permission-mode", "bypassPermissions"}
		if prompt != "" {
			args = append(args, prompt)
		}
		return "claude", args, nil
	case activity.Pi:
		args := []string{}
		if prompt != "" {
			args = append(args, prompt)
		}
		return "pi", args, nil
	case activity.Hermes:
		program := "hermes"
		if _, err := exec.LookPath(program); err != nil {
			program = "hermes-agent"
		}
		args := []string{}
		if prompt != "" {
			args = append(args, prompt)
		}
		return program, args, nil
	case activity.OpenCode:
		args := []string{"--auto"}
		if prompt != "" {
			args = append(args, "--prompt", prompt)
		}
		return "opencode", args, nil
	case activity.Antigravity:
		program := "agy"
		if _, err := exec.LookPath(program); err != nil {
			program = "antigravity"
		}
		args := []string{}
		if prompt != "" {
			args = append(args, "--prompt-interactive", prompt)
		}
		return program, args, nil
	default:
		return "", nil, fmt.Errorf("unsupported harness %q", provider)
	}
}

func (a *App) effectiveCodexReasoningMode() (string, error) {
	if filepath.Base(os.Args[0]) == "sheep0" {
		return "no_reasoning", nil
	}
	return a.settings.CodexReasoningMode()
}

func codexFullPermissionArgs(reasoningMode string) []string {
	args := []string{"--sandbox", "danger-full-access", "--ask-for-approval", "never"}
	mode := strings.TrimSpace(strings.ToLower(reasoningMode))
	if settings.ValidateCodexReasoningMode(reasoningMode) == nil && (mode == "no_reasoning" || mode == "no-thinking" || mode == "no_thinking" || mode == "no-reasoning") {
		args = append(args, "-m", "gpt-5.5", "-p", "no_reasoning", "--disable", "image_generation")
	}
	return args
}

func (a *App) help() string {
	return strings.TrimSpace(`
sheep

Commands:
  create <name> [--into <dir> | --path <dir>] [--harness <name>]
  track <name> --path <dir>
  checkout project [<name> [continue|change-harness <harness>]]
  checkout chat [<id> [continue|change-harness <harness>]]
  checkout chat change-harness imports the readable transcript as a separate native conversation in the target harness.
	  Native chat import supports Pi, Hermes, Codex, Claude, and OpenCode. Antigravity external transcript import is not available yet.
  project-settings <name> harness [pi|hermes|codex|claude|opencode|antigravity|inherit]
  project-settings <name> give alias <display name>
  project-settings <name> pin [on|off]
  project-settings <name> ignore [on|off]
  project-settings <name> path
  project-settings <name> remove
  chat-settings [<id> [pin|ignore [on|off] | alias <display name>]]
  ai-agent [prompt]
  ask [--harness <name>] [--project <name> | --workspace <dir>] <prompt>
  terminal [--harness <name>] [--project <name> | --workspace <dir>]
  terminal --chat <conversation-id>
  settings harness [pi|hermes|codex|claude|opencode|antigravity]
  settings codex-reasoning [default|no_reasoning]
  settings terminal [terminal|ghostty]
  list
  schedule list
  schedule guided <harness>             Create a recurring job through guided prompts
  schedule status <job>
  schedule enable <job>
  schedule disable <job>
  schedule pause <job>
  schedule resume <job>
  schedule restart <job>
  schedule run <job>
  schedule ready
  schedule remove <job>
  schedule remove-all
  schedule prune-once
  schedule get-prompt <job>
  schedule get-time <job>
  schedule pi <job> --prompt <text> --project <name> [recurring schedule flags]
  schedule pi <job> --prompt <text> [--project <name> | --workspace <path>] --at "YYYY-MM-DD HH:MM"
  schedule hermes <job> --prompt <text> --project <name> [recurring schedule flags]
  schedule hermes <job> --prompt <text> [--project <name> | --workspace <path>] --at "YYYY-MM-DD HH:MM"
  schedule codex <job> --prompt <text> --project <name> [recurring schedule flags]
  schedule codex <job> --prompt <text> [--project <name> | --workspace <path>] --at "YYYY-MM-DD HH:MM"
  schedule claude <job> --prompt <text> --project <name> [recurring schedule flags]
  schedule claude <job> --prompt <text> [--project <name> | --workspace <path>] --at "YYYY-MM-DD HH:MM"
  schedule create <job> --provider [pi|hermes|codex|claude|default] --prompt <text> [schedule flags]
  schedule edit <job> [schedule flags] [--prompt <text>] [--project <name>] [--provider <harness>]

Schedule flags:
  --daily HH:MM
  --weekdays HH:MM
  --weekly mon@09:30
  --at "YYYY-MM-DD HH:MM"        One-off schedule at an exact future time.
  --time HH:MM
  --once                         Make explicit --year/--month/--day fields one-off.
  --year YYYY --month M --day D --hour H --minute M [--weekday mon]
  --cwd <dir> --stdout <path> --stderr <path> --env KEY=VALUE
  --no-recurring-fallback

Codex and Claude schedules may use their native command modes. Pi and Hermes schedules always use their native command line interfaces.

Settings:
  sheep settings harness codex      Use Codex for free-text launcher input, checkout, and ai-agent.
  sheep settings harness claude     Use Claude Code for free-text launcher input, checkout, and ai-agent.
  sheep settings harness pi         Use Pi for free-text launcher input, checkout, and ai-agent.
  sheep settings harness hermes     Use Hermes for free-text launcher input, checkout, and ai-agent.
  sheep settings terminal ghostty    Open scheduled interactive jobs in Ghostty instead of Terminal.
  sheep settings codex-reasoning no_reasoning
                                      Run Codex with GPT-5.5, no_reasoning, and image generation disabled.
  sheep settings codex-reasoning default
                                      Use Codex's default reasoning behavior.
  sheep project-settings my-repo harness claude
                                      Override one tracked project to prefer Claude for checkout and schedules.
  sheep project-settings my-repo give alias "Customer Portal"
                                      Set a display name without changing the canonical project path.

Scheduled chat follow-ups:
  Enter sends. Ctrl+J inserts a line break. Long bracketed pastes are summarized in the visible input as [pasted N characters] while the full pasted text is still sent.

Agent workflow:
  1. For a recurring agent job, first choose a sheep project.
  2. If the target directory already exists, run sheep track <name> --path <dir>, then use --project <name>.
  3. If a fresh empty project directory is needed, run sheep create <name> --into <parent-dir>, then use --project <name>.
  4. For one-off agent jobs only, --project/--workspace may be omitted; sheep uses ~/Library/Application Support/sheep/support/workspaces/one-off.
  5. Do not create recurring schedules without --project; the CLI rejects that because recurring jobs need managed project context.

Examples:
  sheep create pm-workspace --into ~/Documents/dev --harness codex
  sheep track product-repo --path ~/Documents/dev/my-repo --harness claude
  sheep settings harness claude
	sheep project-settings product-repo harness codex
	sheep project-settings product-repo give alias "Product Repository"
	sheep project-settings product-repo pin on
	sheep project-settings product-repo ignore on
	sheep checkout
  sheep schedule create repo-review --provider default --project product-repo --daily 10:00 --prompt "Review this repo with the preferred harness."
  sheep schedule pi pm-deadline-review --project pm-workspace --weekdays 09:00 --prompt "Review the project and propose deadline follow-ups."
  sheep schedule codex repo-review --project product-repo --daily 10:00 --prompt "Review this repo for risks, deadlines, and next actions."
  sheep schedule claude repo-review --project product-repo --daily 10:00 --prompt "Review this repo with Claude and summarize risks and next actions."
`)
}
