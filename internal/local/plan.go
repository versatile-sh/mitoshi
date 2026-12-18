// Package local runs commands, workflow jobs and act logs on the developer's machine and records them as local runs.
package local

// Provider is the provider name of every run recorded here.
const Provider = "local"

// StepSpec is one step to execute: a shell command, or an argv run without a shell.
type StepSpec struct {
	Name       string
	Command    string
	Argv       []string
	Env        map[string]string
	Dir        string
	Shell      string
	SkipReason string
}

// Plan is one job to execute: its name, steps and the environment shared by the steps.
type Plan struct {
	Name     string
	Workflow string
	Dir      string
	Env      map[string]string
	Steps    []StepSpec
	Warnings []string
}
