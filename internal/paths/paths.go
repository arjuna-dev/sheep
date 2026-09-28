package paths

import (
	"os"
	"path/filepath"
)

func RootDir() (string, error) {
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
