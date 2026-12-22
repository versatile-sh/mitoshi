//go:build !unix

package extension

const needsBit = false

func openToAll(string) string { return "" }
