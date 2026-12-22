package main

func goTest(pkg, test, where, message string) []string {
	return []string{
		"=== RUN   " + test,
		"--- FAIL: " + test + " (0.42s)",
		"    " + where + ": " + message,
		"FAIL",
		"FAIL\tgithub.com/" + pkg + "\t3.184s",
		"FAIL",
	}
}

func jest(file, line, suite, test, want, got string) []string {
	return []string{
		"FAIL " + file,
		"  ● " + suite + " › " + test,
		"",
		"    expect(received).toBe(expected) // Object.is equality",
		"",
		"    Expected: " + want,
		"    Received: " + got,
		"",
		"      at Object.<anonymous> (" + file + ":" + line + ":26)",
		"",
		"Test Suites: 1 failed, 41 passed, 42 total",
		"Tests:       1 failed, 388 passed, 389 total",
	}
}

func jestTimeout(file, line, suite, test string) []string {
	return []string{
		"FAIL " + file,
		"  ● " + suite + " › " + test,
		"",
		"    thrown: \"Exceeded timeout of 30000 ms for a test.\"",
		"",
		"      at Object.<anonymous> (" + file + ":" + line + ":3)",
		"",
		"Test Suites: 1 failed, 17 passed, 18 total",
		"Tests:       1 failed, 96 passed, 97 total",
	}
}

func vitest(file, line, name, message string) []string {
	return []string{
		"⎯⎯⎯⎯⎯⎯⎯ Failed Tests 1 ⎯⎯⎯⎯⎯⎯⎯",
		"",
		" FAIL  " + file + " > " + name,
		"AssertionError: " + message,
		"",
		" ❯ " + file + ":" + line + ":22",
		"",
		"⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯⎯",
		"",
		" Test Files  1 failed | 118 passed (119)",
		"      Tests  1 failed | 1204 passed (1205)",
	}
}

func eslint(file, at, message, rule string) []string {
	return []string{
		"/home/runner/work/web/web/" + file,
		"  " + at + "  error  " + message + "  " + rule,
		"",
		"✖ 1 problem (1 error, 0 warnings)",
	}
}

var registryReset = []string{
	"npm warn deprecated inflight@1.0.6: This module is not supported, and leaks memory.",
	"npm error code ECONNRESET",
	"npm error network read ECONNRESET",
	"npm error network This is a problem related to network connectivity.",
	"npm error network In most cases you are behind a proxy or have bad network settings.",
}

var pullLimit = []string{
	"#4 [internal] load metadata for docker.io/library/postgres:17",
	"#4 ERROR: toomanyrequests: You have reached your unauthenticated pull rate limit.",
	"ERROR: failed to solve: postgres:17: failed to resolve source metadata",
}

var diskFull = []string{
	"Copying the simulator runtime into the derived data folder",
	"write /Users/runner/Library/Developer/Xcode/DerivedData/index.noindex: no space left on device",
}

var outOfMemory = []string{
	"> Task :app:minifyReleaseWithR8",
	"The daemon used 6.8 GB of the 7 GB of this runner",
	"Killed",
}

var runnerLost = []string{
	"The hosted runner lost communication with the server.",
	"Anything in your workflow that terminates the runner process, starves it for CPU or memory, or blocks its network access can cause this error.",
}
