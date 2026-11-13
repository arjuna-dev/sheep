package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
	"github.com/arjuna-dev/sheep/internal/cliargs"
	"github.com/arjuna-dev/sheep/internal/conversations"
)

func (a *App) terminal(args []string) (string, error) {
	fs := flag.NewFlagSet("terminal", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	harnessText := fs.String("harness", "", "harness to launch")
	projectName := fs.String("project", "", "tracked Sheep project")
	workspace := fs.String("workspace", "", "working directory")
	chatID := fs.String("chat", "", "resume an existing conversation by ID")
	if err := fs.Parse(cliargs.ReorderForFlagSet(args, map[string]bool{
		"harness":   true,
		"project":   true,
		"workspace": true,
		"chat":      true,
	})); err != nil {
		return "", err
	}
	if len(fs.Args()) != 0 {
		return "", errors.New("usage: sheep terminal [--harness <name>] [--project <name> | --workspace <path>]")
	}
	if strings.TrimSpace(*chatID) != "" {
		if strings.TrimSpace(*projectName) != "" || strings.TrimSpace(*workspace) != "" || strings.TrimSpace(*harnessText) != "" {
			return "", errors.New("--chat cannot be combined with --harness, --project, or --workspace")
		}
		return a.terminalChat(strings.TrimSpace(*chatID))
	}
	if strings.TrimSpace(*projectName) != "" && strings.TrimSpace(*workspace) != "" {
		return "", errors.New("--project and --workspace cannot be used together")
	}

	workingDirectory := strings.TrimSpace(*workspace)
	var projectNameForActivity string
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
	workingDirectory, err := filepath.Abs(workingDirectory)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(workingDirectory)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("workspace must be an existing directory")
	}

	harness := strings.TrimSpace(*harnessText)
	if harness == "" && projectNameForActivity != "" {
		project, getErr := a.projects.Get(projectNameForActivity)
		if getErr != nil {
			return "", getErr
		}
		harness = lastProjectHarness(project, "")
	}
	if harness == "" {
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
	reasoningMode, err := a.effectiveCodexReasoningMode()
	if err != nil {
		return "", err
	}
	program, commandArgs, err := agentCommand(string(selected), "", reasoningMode)
	if err != nil {
		return "", err
	}
	if projectNameForActivity != "" {
		if err := a.projects.RecordActivity(projectNameForActivity, string(selected), time.Now().UTC(), "sheep terminal"); err != nil {
			return "", err
		}
	}

	command := exec.Command(program, commandArgs...)
	command.Dir = workingDirectory
	command.Env = os.Environ()
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	return "", command.Run()
}

func (a *App) terminalChat(reference string) (string, error) {
	decorated, err := a.visibleChats()
	if err != nil {
		return "", err
	}
	selected, err := selectChat(decorated, reference)
	if err != nil {
		return "", err
	}
	if !activity.IsInstalled(selected.Harness) {
		return "", fmt.Errorf("%s command not found in PATH", selected.Harness)
	}
	program, args, err := a.chatCommand(selected, selected.Harness, false)
	if err != nil {
		return "", err
	}
	store, err := conversations.NewStore()
	if err != nil {
		return "", err
	}
	if err := store.RecordCheckout(selected.Key(), string(selected.Harness), time.Now().UTC()); err != nil {
		return "", err
	}
	if selected.Path != "" {
		_ = a.projects.RecordActivityAtPath(selected.Path, string(selected.Harness), time.Now().UTC(), "sheep desktop")
	}
	command := exec.Command(program, args...)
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
