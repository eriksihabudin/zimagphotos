package main

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var embeddedVersion string

// buildVersion can be overridden at build time via:
// -ldflags "-X main.buildVersion=1.0.0"
var buildVersion string

// getAppVersion returns the application version from buildVersion ldflag or embedded VERSION file.
func getAppVersion() string {
	if v := strings.TrimPrefix(strings.TrimSpace(buildVersion), "v"); v != "" {
		return v
	}
	return strings.TrimPrefix(strings.TrimSpace(embeddedVersion), "v")
}
