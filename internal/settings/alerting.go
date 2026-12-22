package settings

// Alerting says how the rules and the sinks may be changed in the page. A reason stands for the part that only its file may change, Paste says that the
// server can keep an address, which it does in Folder, and Variables names the ones of its environment that a sink may use.
type Alerting struct {
	Folder      string   `json:"-"`
	RulesReason string   `json:"rules_reason,omitempty"`
	SinksReason string   `json:"sinks_reason,omitempty"`
	Paste       bool     `json:"paste"`
	Variables   []string `json:"variables"`
}
