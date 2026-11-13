package ui

// CheckoutActionOrder is shared by terminal and desktop checkout menus.
func CheckoutActionOrder() []string {
	return []string{"continue", "change-harness", "pin", "ignore", "alias"}
}

// OrderCheckoutActions keeps the terminal menu aligned with other clients.
func OrderCheckoutActions(actions map[string]Command) []Command {
	out := make([]Command, 0, len(actions))
	for _, key := range CheckoutActionOrder() {
		if action, ok := actions[key]; ok {
			out = append(out, action)
		}
	}
	return out
}

// LauncherPlaceholders exposes the exact rotating prompt text used by Sheep.
func LauncherPlaceholders() []string {
	hints := suggestionHints()
	out := make([]string, len(hints))
	for i := range hints {
		out[i] = placeholderFor(hints, i, false, "")
	}
	return out
}
