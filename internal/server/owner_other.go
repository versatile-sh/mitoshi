//go:build !unix

package server

import "os"

func ownedByCurrentUser(os.FileInfo) bool { return true }
