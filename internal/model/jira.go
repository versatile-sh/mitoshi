package model

// JiraProject is where a person can open an issue in Jira: the address of the site and the numbers of a project and an issue type there.
type JiraProject struct {
	Site      string `json:"site"`
	Project   int    `json:"project"`
	IssueType int    `json:"issue_type"`
}
