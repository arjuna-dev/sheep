package paths

import (
	"os"
	"path/filepath"
	"strings"
)

// HomeEnv overrides the directory holding projects, settings and conversation
// state. Tests set it so they never touch the real store, and it gives anyone
// running several configurations a way to keep them apart.
const HomeEnv = "SHEEP_HOME"

func RootDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv(HomeEnv)); override != "" {
		root := filepath.Clean(override)
		if err := os.MkdirAll(root, 0o755); err != nil {
			return "", err
		}
		return root, nil
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	root := filepath.Join(configDir, "sheep")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	return root, nil
}

func ProjectsDir() (string, error) {
	return subDir("projects")
}

func SupportDir() (string, error) {
	return subDir("support")
}

func AgentWorkspaceDir() (string, error) {
	return subDir("ai-agent")
}

func subDir(name string) (string, error) {
	root, err := RootDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", err
	}
	return path, nil
}
