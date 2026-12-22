package extension

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/config"
)

//go:embed templates
var templates embed.FS

const (
	templateName = "my-extension"
	templateEnv  = "MY_EXTENSION"
	programKind  = "-program"
)

// Template is an extension to start from: the files of one kind, or of the kind with a program of its own.
type Template struct {
	Kind    string         `json:"kind"`
	Program bool           `json:"program"`
	Files   []TemplateFile `json:"files"`
}

// TemplateFile is one file of a Template; Exec says that it is a program.
type TemplateFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
	Exec bool   `json:"exec,omitempty"`
}

// Templates returns a template for every kind, and a second one for the kinds that may be a program.
func Templates() []Template {
	var out []Template
	for _, kind := range Kinds {
		for _, program := range []bool{false, true} {
			if t, err := TemplateOf(kind, templateName, program); err == nil {
				out = append(out, t)
			}
		}
	}
	return out
}

// TemplateOf returns the files of a new extension called name.
func TemplateOf(kind, name string, program bool) (Template, error) {
	t := Template{Kind: kind, Program: program}
	if !slices.Contains(Kinds, kind) {
		return t, fmt.Errorf("the kind must be one of %s, got %q", strings.Join(Kinds, ", "), kind)
	}
	if !config.ExtensionName(name) {
		return t, fmt.Errorf("the name %q must be a lower-case letter and then at most 31 letters, digits or dashes", name)
	}
	dir := path.Join("templates", kind)
	if program {
		dir += programKind
	}
	names := strings.NewReplacer(templateName, name, templateEnv, strings.ToUpper(strings.ReplaceAll(name, "-", "_")))
	err := fs.WalkDir(templates, dir, func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := templates.ReadFile(at)
		t.Files = append(t.Files, TemplateFile{Name: strings.TrimPrefix(at, dir+"/"), Text: names.Replace(string(b)), Exec: path.Ext(at) == ".py"})
		return err
	})
	if err != nil {
		return t, fmt.Errorf("a %s is data only and brings no program", kind)
	}
	slices.SortStableFunc(t.Files, func(a, b TemplateFile) int {
		switch config.ManifestName {
		case a.Name:
			return -1
		case b.Name:
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return t, nil
}

// Write puts the files of t in a new folder called name in dir and returns that folder; it never changes one that is there.
func (t Template) Write(dir, name string) (string, error) {
	home := filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("the folder %s cannot be made", dir)
	}
	if err := os.Mkdir(home, 0o700); errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("%s is there already", home)
	} else if err != nil {
		return "", fmt.Errorf("the folder %s cannot be made", home)
	}
	for _, f := range t.Files {
		at, mode := filepath.Join(home, filepath.FromSlash(f.Name)), fs.FileMode(0o600)
		if f.Exec {
			mode = 0o700
		}
		err := os.MkdirAll(filepath.Dir(at), 0o700)
		if err == nil {
			err = os.WriteFile(at, []byte(f.Text), mode)
		}
		if err != nil {
			return "", fmt.Errorf("the file %s cannot be written", at)
		}
	}
	return home, nil
}
