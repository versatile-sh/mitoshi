package model

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"
)

// Dependabot is the name all updates of Dependabot go by.
const Dependabot = "Dependabot"

var (
	dependabotRun = regexp.MustCompile(`^([a-z][a-z_]*) in (.+?)(?: for (.+))? - Update #[0-9]+$`)

	packageSystems = map[string]string{"npm_and_yarn": "npm", "go_modules": "Go modules", "github_actions": "GitHub Actions"}
)

// WorkflowOf returns the workflow that a run with this workflow name belongs to.
// Dependabot names each of its runs after the update, so they all go under its own name.
func WorkflowOf(name string) string {
	if dependabotRun.MatchString(name) {
		return Dependabot
	}
	return name
}

// OfWorkflow reports whether a run with this workflow name is one of the asked workflow; an empty one asks for every run.
func OfWorkflow(name, asked string) bool {
	return asked == "" || strings.EqualFold(WorkflowOf(name), WorkflowOf(asked))
}

// WorkflowInWords returns how a sentence names a run of this workflow: an update of Dependabot also says what it updates, such as "Dependabot: npm in /docs for glob".
func WorkflowInWords(workflow string) string {
	if update := UpdateOf(workflow); update != "" {
		return Dependabot + ": " + update
	}
	return workflow
}

// TitleOf returns the title of a run as a person reads it, for an update of Dependabot the words of UpdateOf.
func TitleOf(title string) string { return cmp.Or(UpdateOf(title), title) }

// UpdateOf tells in words what a run of Dependabot updates, such as "npm in /docs for glob", and nothing for the name of any other run.
func UpdateOf(name string) string {
	parts := dependabotRun.FindStringSubmatch(name)
	if parts == nil {
		return ""
	}
	system, known := packageSystems[parts[1]]
	if !known {
		system = strings.ReplaceAll(parts[1], "_", " ")
	}
	folders := strings.Split(parts[2], ", ")
	words := system + " in " + folders[0]
	if folders[0] == "/." {
		words = system + " in /"
	}
	switch more := len(folders) - 1; {
	case more == 1:
		words += " and 1 more folder"
	case more > 1:
		words += fmt.Sprintf(" and %d more folders", more)
	}
	if parts[3] != "" {
		words += " for " + parts[3]
	}
	return words
}
