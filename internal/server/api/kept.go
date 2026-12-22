package api

import "github.com/versatile-sh/mitoshi/internal/model"

const (
	keptBytes = 64 << 20

	sizeKeptRow = 320
	sizeKeptRun = 700
)

func textBytes(in ...string) int {
	n := 0
	for _, s := range in {
		n += len(s)
	}
	return n
}

func sizeOfCases(list []model.TestCase) int {
	n := 0
	for i := range list {
		c := &list[i]
		n += sizeKeptRow/2 + textBytes(c.Suite, c.Name, c.File, c.Project)
	}
	return n
}

func sizeOfRunTests(t model.RunTests) int {
	n := sizeKeptRow + sizeOfCases(t.Cases)
	for _, list := range t.ByJob {
		n += sizeKeptRow + sizeKeptRow/2*len(list)
	}
	for i := range t.VTC {
		n += sizeKeptRun + sizeKeptRow/2*len(t.VTC[i].Units)
	}
	return n
}

func sizeOfRepoE2E(r e2eOfRepo) int {
	n := sizeKeptRow + sizeKeptRun*len(r.runs)
	for i := range r.specs {
		n += sizeKeptRow + textBytes(r.specs[i].Path)
	}
	for i := range r.tests {
		n += sizeKeptRow + textBytes(r.tests[i].Spec) + textBytes(r.tests[i].TitlePath...)
	}
	for i := range r.errors {
		n += sizeKeptRow + textBytes(r.errors[i].Message)
	}
	return n
}
