package activity

// HarnessInfo is the desktop-facing catalog of supported harnesses. Website
// and install instructions are published as display data; Sheep still checks
// the user's PATH before launching a runtime.
type HarnessInfo struct {
	Name             string `json:"name"`
	Installed        bool   `json:"installed"`
	Website          string `json:"website"`
	InstallCommand   string `json:"installCommand"`
	SupportsSchedule bool   `json:"supportsSchedule"`
}

// HarnessCatalog returns stable metadata for every adapter known to Sheep.
func HarnessCatalog() []HarnessInfo {
	metadata := map[Harness]struct {
		website        string
		installCommand string
		schedule       bool
	}{
		Pi:          {"https://pi.dev/", "curl -fsSL https://pi.dev/install.sh | sh", true},
		Hermes:      {"https://hermesagent.nousresearch.com/", "curl -fsSL https://hermes-agent.nousresearch.com/install.sh | bash", true},
		Codex:       {"https://developers.openai.com/codex/cli/", "npm install -g @openai/codex", true},
		Claude:      {"https://docs.anthropic.com/en/docs/claude-code/overview", "curl -fsSL https://claude.ai/install.sh | bash", true},
		OpenCode:    {"https://opencode.ai/", "npm install -g opencode-ai", false},
		Antigravity: {"https://antigravity.google/docs/cli/overview", "curl -fsSL https://antigravity.google/cli/install.sh | bash", false},
	}
	out := make([]HarnessInfo, 0, len(supportedHarnesses))
	for _, harness := range supportedHarnesses {
		info := metadata[harness]
		out = append(out, HarnessInfo{
			Name:             string(harness),
			Installed:        IsInstalled(harness),
			Website:          info.website,
			InstallCommand:   info.installCommand,
			SupportsSchedule: info.schedule,
		})
	}
	return out
}
