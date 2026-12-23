package mcp

const maxNames = 50

// Public returns an error whose message is safe to show a tool caller verbatim; any other error is reduced to a generic message.
func Public(msg string) error { return publicError{msg: msg} }

// Choices is Public for a name that does not exist: the caller also gets the names that do, as text of CI under untrusted.names.
func Choices(msg string, names []string) error { return choicesError{Public(msg), names} }
