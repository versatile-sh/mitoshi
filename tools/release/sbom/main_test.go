package main

import (
	"os"
	"path/filepath"
	"testing"
)

const mit = "Permission is hereby granted, free of charge, to any person, to deal in the Software without restriction, including without limitation the rights to use"

func TestTheLicenceOfAModuleIsWhatItsAuthorsShip(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		want  string
		from  string
	}{
		"a licence file": {
			map[string]string{"LICENSE": mit, "README.md": "## License\n\nApache-2.0\n"}, "MIT", "LICENSE",
		},
		"two licence files": {
			map[string]string{"LICENSE": mit, "COPYING": "Mozilla Public License"}, "MIT AND MPL", "COPYING",
		},
		"only its name, under the heading of a readme": {
			map[string]string{"README.md": "# x\n\n## License\n\nMIT\n\n## Author\n\nSomebody\n"}, "MIT", "README.md",
		},
		"only its name, at the end of a readme with the line ends of Windows": {
			map[string]string{"README.md": "# x\r\n\r\n## Licence\r\n\r\nBSD-3-Clause\r\n"}, "BSD-3-Clause", "README.md",
		},
		"a name that is not allowed": {
			map[string]string{"README.md": "## License\n\nGPL-3.0-only\n"}, "NOASSERTION", "",
		},
		"more than a name": {
			map[string]string{"README.md": "## License\n\nMIT or GPL-3.0, see the files\n"}, "NOASSERTION", "",
		},
		"a second licence under the first": {
			map[string]string{"README.md": "## License\n\nMIT\n\nParts are under GPL-3.0.\n"}, "NOASSERTION", "",
		},
		"a licence file with a text nobody knows": {
			map[string]string{"LICENSE": "All rights reserved", "README.md": "## License\n\nMIT\n"}, "NOASSERTION", "LICENSE",
		},
		"nothing": {map[string]string{"README.md": "# x\n"}, "NOASSERTION", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for file, text := range c.files {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, files := licenceOf(dir)
			if got != c.want {
				t.Errorf("licence %q, want %q", got, c.want)
			}
			if first := append(files, "")[0]; c.from == "" && first != "" || c.from != "" && filepath.Base(first) != c.from {
				t.Errorf("read from %q, want %q", first, c.from)
			}
		})
	}
}
