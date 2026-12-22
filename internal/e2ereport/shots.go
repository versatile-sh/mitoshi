package e2ereport

import (
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type shotKey struct {
	stem    digest
	attempt int
	failed  bool
}

var (
	attemptSuffix = regexp.MustCompile(` \(attempt (\d{1,3})\)$`)
	hookShot      = regexp.MustCompile(`^(.*) -- (?:before|after) (?:all|each) hook(?: .*?)??( \(failed\))?(?: \(attempt (\d{1,3})\))?(?: \(\d{1,3}\))?\.png$`)
)

func lettersOnly(r rune) rune {
	if unicode.IsLetter(r) || unicode.IsNumber(r) {
		return r
	}
	return -1
}

func stemOf(s string) digest {
	if s = strings.Map(lettersOnly, s); s == "" {
		return digest{}
	}
	return digestOf(s)
}

func testShot(name string) shotKey {
	name, n := strings.TrimSuffix(name, ".png"), 1
	if m := attemptSuffix.FindStringSubmatch(name); m != nil {
		n, _ = strconv.Atoi(m[1])
		name = strings.TrimSuffix(name, m[0])
	}
	return shotKey{stem: stemOf(strings.TrimSuffix(name, " (failed)")), attempt: n}
}

func shotOfHook(name string) (key shotKey, ok bool) {
	if !strings.Contains(name, " hook") {
		return shotKey{}, false
	}
	m := hookShot.FindStringSubmatch(name)
	if m == nil {
		return shotKey{}, false
	}
	key = shotKey{stemOf(m[1]), 1, m[2] != ""}
	if m[3] != "" {
		key.attempt, _ = strconv.Atoi(m[3])
	}
	return key, key.stem != digest{}
}

func hookOwners(tests []model.E2ETestRecord, shots []string) map[shotKey]*model.E2EAttempt {
	wanted, owner := map[shotKey]bool{}, map[shotKey]*model.E2EAttempt{}
	for _, file := range shots {
		if key, ok := shotOfHook(path.Base(file)); ok {
			wanted[key] = true
		}
	}
	if len(wanted) == 0 {
		return owner
	}
	claim := func(key shotKey, a *model.E2EAttempt) {
		if held, taken := owner[key]; taken && held != a {
			owner[key] = nil
		} else if wanted[key] {
			owner[key] = a
		}
	}
	for i := range tests {
		titles := tests[i].Test.TitlePath
		for outer := range titles {
			stem := stemOf(strings.Join(titles[:outer], "") + titles[len(titles)-1])
			for j := range tests[i].Attempts {
				a := &tests[i].Attempts[j]
				claim(shotKey{stem, j + 1, false}, a)
				if a.Status == model.E2EAttemptFailed {
					claim(shotKey{stem, j + 1, true}, a)
				}
			}
		}
	}
	return owner
}

func (d *cypressDecoder) share(tests []model.E2ETestRecord, stems []digest, shots []string, spec *ranSpec) {
	if len(shots) == 0 {
		return
	}
	owner, hooks := map[shotKey]*model.E2EAttempt{}, hookOwners(tests, shots)
	for i := range tests {
		for j := range tests[i].Attempts {
			if key := (shotKey{stem: stems[i], attempt: j + 1}); stems[i] != (digest{}) && owner[key] == nil {
				owner[key] = &tests[i].Attempts[j]
			}
		}
	}
	for _, file := range shots {
		list, name := &spec.media, path.Base(file)
		a := owner[testShot(name)]
		if key, ok := shotOfHook(name); a == nil && ok {
			a = hooks[key]
		}
		if a != nil {
			list = &a.Media
		} else {
			name = ""
		}
		if len(*list) >= maxMedia || !d.room.take(sizeMedia+textSize(name, file), forErrors) {
			d.out.note(model.SkipTruncated, 1)
			continue
		}
		*list = append(*list, newMedia(name, "", file, false))
	}
}
