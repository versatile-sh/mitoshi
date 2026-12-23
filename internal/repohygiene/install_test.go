package repohygiene

import (
	"bytes"
	"os"
	"regexp"
	"testing"
)

func TestTheInstallerIsFetchedOverHTTPS(t *testing.T) {
	t.Parallel()
	all, err := published()
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	address, told := regexp.MustCompile(`(\S*?)(?:mitoshi\.versatile\.sh|\$site)/install\b`), 0
	look := func(name string, data []byte) {
		for _, found := range address.FindAllSubmatch(data, -1) {
			told++
			if !bytes.HasSuffix(found[1], []byte("https://")) {
				t.Errorf("%s fetches the installer without https: %s", name, found[0])
			}
		}
	}
	look("install.sh", script)
	for name, data := range all {
		look(name, data)
	}
	if told < 10 {
		t.Errorf("only %d places tell how to install", told)
	}
}
