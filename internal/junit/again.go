package junit

import "github.com/versatile-sh/mitoshi/internal/model"

// Merge makes one result of the results of one test, as inside one report: a test that failed and then passed is flaky.
func Merge(cases []model.TestCase) []model.TestCase {
	out, index := make([]model.TestCase, 0, len(cases)), map[string]int{}
	for _, c := range cases {
		out = merge(out, index, c)
	}
	return out
}
