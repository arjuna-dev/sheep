package app

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
	"github.com/arjuna-dev/sheep/internal/cliargs"
)

func (a *App) ask(args []string) (string, error) {
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	harnessText := fs.String("harness", "", "harness to use")
	projectName := fs.String("project", "", "tracked Sheep project")
	workspace := fs.String("workspace", "", "working directory")
	if err := fs.Parse(cliargs.ReorderForFlagSet(args, map[string]bool{
		"harness":   true,
		"project":   true,
		"workspace": true,
	})); err != nil {
		return "", err
	}
	if strings.TrimSpace(*projectName) != "" && strings.TrimSpace(*workspace) != "" {
		return "", errors.New("--project and --workspace cannot be used together")
	}
	prompt := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if prompt == "" {
		return "", errors.New("usage: sheep ask [--harness <name>] [--project <name> | --workspace <dir>] <prompt>")
	}
	workingDirectory := strings.TrimSpace(*workspace)
	projectNameForActivity := ""
	if strings.TrimSpace(*projectName) != "" {
		project, err := a.projects.Get(*projectName)
		if err != nil {
			return "", err
		}
		if project.Ignored {
			return "", fmt.Errorf("project %s is ignored", project.DisplayName())
		}
		workingDirectory = project.Path
		projectNameForActivity = project.Name
	}
	if workingDirectory == "" {
		var err error
		workingDirectory, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	if info, err := os.Stat(workingDirectory); err != nil || !info.IsDir() {
		return "", errors.New("workspace must be an existing directory")
	}

	harness := strings.TrimSpace(*harnessText)
	if harness == "" && projectNameForActivity != "" {
		project, err := a.projects.Get(projectNameForActivity)
		if err != nil {
			return "", err
		}
		harness = lastProjectHarness(project, "")
	}
	if harness == "" {
		var err error
		harness, err = a.settings.DefaultHarness()
		if err != nil {
			return "", err
		}
	}
	selected, err := activity.NormalizeHarness(harness)
	if err != nil {
		return "", err
	}
	if selected == "" {
		return "", errors.New("a harness is required")
	}
	if !activity.IsInstalled(selected) {
		return "", fmt.Errorf("%s command not found in PATH", selected)
	}
	program, commandArgs, err := askCommand(string(selected), prompt)
	if err != nil {
		return "", err
	}
	if _, lookupErr := exec.LookPath(program); lookupErr != nil {
		switch selected {
		case activity.Hermes:
			program = "hermes-agent"
		case activity.Antigravity:
			program = "antigravity"
		}
	}
	if projectNameForActivity != "" {
		if err := a.projects.RecordActivity(projectNameForActivity, string(selected), time.Now().UTC(), "sheep ask"); err != nil {
			return "", err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, program, commandArgs...)
	command.Dir = workingDirectory
	command.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(stdout.String())
		}
		if message != "" {
			return "", fmt.Errorf("%s ask failed: %w: %s", selected, err, message)
		}
		return "", fmt.Errorf("%s ask failed: %w", selected, err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func askCommand(harness, prompt string) (string, []string, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", nil, errors.New("prompt cannot be empty")
	}
	switch harness {
	case "codex":
		return "codex", []string{"exec", "--sandbox", "read-only", "--ask-for-approval", "never", prompt}, nil
	case "claude":
		return "claude", []string{"-p", prompt, "--permission-mode", "plan"}, nil
	case "pi":
		return "pi", []string{"--tools", "read,grep,find,ls", "--print", prompt}, nil
	case "hermes":
		return "hermes", []string{"chat", "--oneshot", "--toolsets", "safe", "-q", prompt}, nil
	case "opencode":
		return "opencode", []string{"run", "--agent", "plan", prompt}, nil
	case "antigravity":
		return "agy", []string{"--sandbox", "--print", prompt}, nil
	default:
		return "", nil, fmt.Errorf("unsupported harness %q", harness)
	}
}
