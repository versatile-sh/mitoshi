//go:build unix

package extension

import "os"

const needsBit = true

func openToAll(path string) string {
	if st, err := os.Stat(path); err == nil && st.Mode().Perm()&0o002 != 0 {
		return path
	}
	return ""
}
