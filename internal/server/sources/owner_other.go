//go:build !unix

package sources

import "os"

func ownedByCurrentUser(os.FileInfo) bool { return true }
