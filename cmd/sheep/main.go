package main

import (
	"fmt"
	"os"

	"github.com/arjuna-dev/sheep/internal/app"
	"github.com/arjuna-dev/sheep/internal/compat"
)

// Build metadata, overridden at release time via -ldflags.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	// Honour DECLAW_* variables from before the rename.
	compat.AdoptLegacyEnv()

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Printf("sheep %s (commit %s, built %s)\n", version, commit, date)
			os.Exit(0)
		}
	}

	application, err := app.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	code := application.Run(os.Args[1:])
	os.Exit(code)
}
