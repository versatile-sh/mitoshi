package e2ereport

import "strings"

func relative(root, file string) string {
	root, file = strings.ReplaceAll(root, `\`, "/"), strings.ReplaceAll(file, `\`, "/")
	if root != "" {
		if rest, ok := strings.CutPrefix(file, strings.TrimSuffix(root, "/")+"/"); ok {
			return rest
		}
	}
	return file
}
