package ui

// Suggestion is one thing the free-text prompt can do. Prompt is injected into
// the input when the user picks it from the Ask sheep menu; several are
// deliberately incomplete because the agent needs a detail only the user has,
// such as a project name or a time.
type Suggestion struct {
	// Hint is the short form shown as a rotating placeholder.
	Hint string
	// Description explains the capability in the Ask sheep menu.
	Description string
	// Prompt is the text placed in the input, ready for the user to finish.
	Prompt string
	// NeedsCompletion marks prompts that are unusable until the user fills in
	// a detail, so the menu can say so rather than looking broken.
	NeedsCompletion bool
}

// Suggestions lists what the free-text prompt can be asked to do. Every entry
// maps to something the management agent can actually carry out through the
// sheep CLI; nothing here is aspirational.
func Suggestions() []Suggestion {
	return []Suggestion{
		{
			Hint:            "start a new project in a specific harness",
			Description:     "Create a project and open it in the harness you name",
			Prompt:          "Create a new project called  and open it in Codex",
			NeedsCompletion: true,
		},
		{
			Hint:            "schedule work in plain English",
			Description:     "Describe a recurring or one-off job and let sheep build the schedule",
			Prompt:          "Every weekday at 09:00, run Codex in my project  and ",
			NeedsCompletion: true,
		},
		{
			Hint:            "find a past chat and pick it up",
			Description:     "Search your conversations across every harness and resume one",
			Prompt:          "Find my recent conversation about  and continue it",
			NeedsCompletion: true,
		},
		{
			Hint:        "move a conversation to another harness",
			Description: "Continue an existing chat in a different agent",
			Prompt:      "Continue my last Codex conversation in Claude",
		},
		{
			Hint:        "see what is scheduled",
			Description: "List installed jobs with their times and status",
			Prompt:      "Show me everything I have scheduled and when it next runs",
		},
		{
			Hint:            "pause or remove a schedule",
			Description:     "Disable, pause or delete a job by describing it",
			Prompt:          "Pause the scheduled job called ",
			NeedsCompletion: true,
		},
		{
			Hint:        "track the current directory",
			Description: "Add the directory you are in as a sheep project",
			Prompt:      "Track the directory I am in right now as a project",
		},
		{
			Hint:            "tidy up your project list",
			Description:     "Pin, hide or rename projects so the list matches how you work",
			Prompt:          "Pin my project  to the top and hide the ones I have not used in months",
			NeedsCompletion: true,
		},
		{
			Hint:        "change your default harness",
			Description: "Set which agent sheep uses when you do not say",
			Prompt:      "Make Claude my default harness",
		},
		{
			Hint:        "ask what sheep can do",
			Description: "Have the agent explain the CLI in its own words",
			Prompt:      "What can you help me do with sheep?",
		},
	}
}

// suggestionHints returns just the rotating placeholder phrases.
func suggestionHints() []string {
	all := Suggestions()
	hints := make([]string, 0, len(all))
	for _, suggestion := range all {
		hints = append(hints, suggestion.Hint)
	}
	return hints
}

// AskSheepCommands builds the Ask sheep menu: one entry per capability, each
// loading a ready-to-finish prompt into the input rather than running blind.
func AskSheepCommands() []Command {
	all := Suggestions()
	commands := make([]Command, 0, len(all))
	for _, suggestion := range all {
		description := suggestion.Description
		if suggestion.NeedsCompletion {
			description += " (fill in the blank before sending)"
		}
		commands = append(commands, Command{
			Name:        suggestion.Hint,
			Description: description,
			Insert:      suggestion.Prompt,
		})
	}
	return commands
}
