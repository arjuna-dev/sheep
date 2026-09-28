// Package compat bridges the declaw-era naming to sheep.
//
// The tool was renamed from sheep to sheep. Scheduled launchd jobs, shell
// profiles, and agent scripts written against the old names still exist on
// users' machines, so the old names keep working instead of failing silently.
package compat

import (
	"os"
	"strings"
)

// legacyPrefix and currentPrefix are the environment variable namespaces.
const (
	legacyPrefix  = "DECLAW_"
	currentPrefix = "SHEEP_"
)

// AdoptLegacyEnv copies any DECLAW_* variable to its SHEEP_* equivalent when
// the new name is unset. Call once at startup, before anything reads config.
//
// The new name always wins: a user migrating scripts can set both during the
// transition without the stale value overriding the intended one.
func AdoptLegacyEnv() {
	for _, entry := range os.Environ() {
		separator := strings.IndexByte(entry, '=')
		if separator <= 0 {
			continue
		}
		name := entry[:separator]
		if !strings.HasPrefix(name, legacyPrefix) {
			continue
		}
		renamed := currentPrefix + strings.TrimPrefix(name, legacyPrefix)
		if _, exists := os.LookupEnv(renamed); exists {
			continue
		}
		os.Setenv(renamed, entry[separator+1:])
	}
}
