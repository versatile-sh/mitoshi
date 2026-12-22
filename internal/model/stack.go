package model

import "slices"

// The tools other than browser suites whose results make a test run; StackJUnit is a report that does not tell its tool.
const (
	StackWebdriverIO = "webdriverio"
	StackGo          = "go"
	StackPytest      = "pytest"
	StackJest        = "jest"
	StackVitest      = "vitest"
	StackNode        = "node"
	StackMocha       = "mocha"
	StackBats        = "bats"
	StackRust        = "rust"
	StackDotnet      = "dotnet"
	StackJava        = "java"
	StackRSpec       = "rspec"
	StackPHPUnit     = "phpunit"
	StackSwift       = "swift"
	StackElixir      = "elixir"
	StackGoogleTest  = "googletest"
	StackTAP         = "tap"
	StackJUnit       = "junit"
)

// Stack is a tool that runs tests: Unit and Units are its own words for what holds them, and Browser says that it drives a browser.
type Stack struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Unit    string `json:"unit"`
	Units   string `json:"units"`
	Browser bool   `json:"browser,omitempty"`
}

var stacks = []Stack{
	{E2EPlaywright, "Playwright", "spec", "specs", true},
	{E2ECypress, "Cypress", "spec", "specs", true},
	{StackWebdriverIO, "WebdriverIO", "spec", "specs", true},
	{StackGo, "Go", "package", "packages", false},
	{StackPytest, "pytest", "file", "files", false},
	{StackJest, "Jest", "file", "files", false},
	{StackVitest, "Vitest", "file", "files", false},
	{StackNode, "Node.js", "file", "files", false},
	{StackMocha, "Mocha", "file", "files", false},
	{StackBats, "Bats", "file", "files", false},
	{StackRust, "Rust", "crate", "crates", false},
	{StackDotnet, ".NET", "class", "classes", false},
	{StackJava, "Java", "class", "classes", false},
	{StackRSpec, "RSpec", "spec", "specs", false},
	{StackPHPUnit, "PHPUnit", "class", "classes", false},
	{StackSwift, "Swift", "class", "classes", false},
	{StackElixir, "ExUnit", "module", "modules", false},
	{StackGoogleTest, "GoogleTest", "suite", "suites", false},
	{StackTAP, "TAP", "group", "groups", false},
	{StackJUnit, "JUnit XML", "class", "classes", false},
}

// StackOf returns the stack with the given id; one that is not known is named by its id and holds its tests in files.
func StackOf(id string) Stack {
	if i := slices.IndexFunc(stacks, func(s Stack) bool { return s.ID == id }); i >= 0 {
		return stacks[i]
	}
	return Stack{ID: id, Name: id, Unit: "file", Units: "files"}
}

// Stacks returns every stack that is known, browser suites first.
func Stacks() []Stack { return slices.Clone(stacks) }
