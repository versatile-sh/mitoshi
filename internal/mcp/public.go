package mcp

// Public returns an error whose message is safe to show a tool caller verbatim; any other error is reduced to a generic message.
func Public(msg string) error { return publicError{msg: msg} }
