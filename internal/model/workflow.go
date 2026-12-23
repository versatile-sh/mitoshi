package model

import (
	"regexp"
	"strings"
)

const updatesOf = "Dependabot · "

var (
	dependabotRun = regexp.MustCompile(`^([a-z][a-z_]*) in (.+) - Update #[0-9]+$`)

	packageSystems = map[string]string{"npm_and_yarn": "npm", "go_modules": "Go modules", "github_actions": "GitHub Actions"}
)

// WorkflowOf returns the workflow that a run with this workflow name belongs to.
// Dependabot names each of its runs after the update, so they go under its name and the package system.
func WorkflowOf(name string) string {
	parts := dependabotRun.FindStringSubmatch(name)
	if parts == nil {
		return name
	}
	if system, ok := packageSystems[parts[1]]; ok {
		return updatesOf + system
	}
	return updatesOf + strings.ReplaceAll(parts[1], "_", " ")
}

// UpdateOf returns what a run of Dependabot updates, such as "/docs for glob", and nothing for the name of any other run.
func UpdateOf(name string) string {
	if parts := dependabotRun.FindStringSubmatch(name); parts != nil {
		return parts[2]
	}
	return ""
}
