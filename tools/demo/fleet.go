package main

import "slices"

func fleet(vtcJobs []jobSpec) []repoSpec {
	return []repoSpec{vtc(vtcJobs), vxc(), mitoshi(), shinsoku(), webShop(), ordersAPI(), designKit(), mobileApp(), docsSite()}
}

func registryOutage(job string, merges ...int) causeSpec {
	return causeSpec{id: "registry-reset", job: job, step: "Run npm ci", on: "any", from: 3.14, to: 2.98, rate: 0.95, main: merges, log: registryReset}
}

func vtc(ci []jobSpec) repoSpec {
	lint := jobs(
		job("golangci-lint run ./...", 92, golang(21)...),
		job("vxlint ./...", 38, golang(19)...),
		job("actionlint", 11),
	)
	for i, n := range []string{"golangci-lint", "vxlint", "actionlint"} {
		lint[i].name = n
	}
	return repoSpec{
		name: "vtc",
		workflows: []workflowSpec{
			{name: "ci", number: 1117, on: "all", jobs: ci, drift: rampSince(3, 1.12)},
			{name: "lint", number: 1290, on: "pr", jobs: lint, drift: steady},
		},
		causes: []causeSpec{
			{id: "plan-order", job: "test-shard (2)", step: "Run test shard 2", on: "pr", from: 12.5, to: 6, rate: 0.3, log: goTest("versatile-sh/vtc/internal/plan", "TestPlanKeepsTheOrderOfTheReport", "plan_test.go:214", "want shard 2 after shard 1, got [1 3 2]")},
			{id: "race-cache", job: "race (4)", step: "Run race shard 4", on: "pr", from: 14, to: 0.4, rate: 0.12, flaky: true, main: []int{703}, log: goTest("versatile-sh/vtc/internal/cache", "TestEvictUnderLoad", "evict_test.go:91", "entry evicted while a reader held it")},
			{id: "windows-path", job: "portability (windows-latest, windows, 4, 1)", step: "Plan, then run shard 1 of 4", on: "pr", from: 5, to: 0.9, rate: 0.25, main: []int{704}, log: goTest("versatile-sh/vtc/internal/runner", "TestJestPathsOnWindows", "jest_test.go:77", `want src\cart.test.ts, got src/cart.test.ts`)},
			{id: "unused-shard", job: "golangci-lint", step: "Run golangci-lint run ./...", on: "pr", from: 9, to: 2, rate: 0.16, log: []string{"internal/plan/shard.go:71:6: func `mergeShards` is unused (unused)", "func mergeShards(a, b Shard) Shard {", "     ^", "1 issues:", "* unused: 1"}},
		},
		prs: []prSpec{
			{number: 712, title: "Batch Playwright and Jest suites", author: "dev", branch: "fix/674-playwright-jest-batch", state: "open", review: "REVIEW_REQUIRED", merge: "BEHIND", reviewers: []string{"maria"}, opened: 25.3, updated: 0.66, pushed: 0.86, pushes: 3, sha: "9f3c2ab41d7e0c5b8a61f4d92e7b30c1a5d8e6f2", labels: []string{"ci"}},
			{number: 709, title: "Speed up race shards", author: "maria", branch: "feat/vtc-shards", state: "open", review: "CHANGES_REQUESTED", merge: "BLOCKED", reviewers: []string{"lee"}, approved: []string{"ana"}, opened: 50, updated: 2.04, pushes: 3, sha: "1a7e5d3c9b2f4081736ce5da4b90f812c3d7a6e5"},
			{number: 706, title: "Cache the module download step", author: "lee", branch: "chore/module-cache", state: "open", draft: true, review: "REVIEW_REQUIRED", merge: "DRAFT", opened: 74, updated: 7.3, pushes: 2, sha: "5c2d9e8a7b1f30462d5e8c91a7f3b0d46e2c8a19"},
			{number: 701, title: "Retry flaky portability jobs", author: "sam", branch: "fix/portability-retry", state: "open", review: "CHANGES_REQUESTED", merge: "BLOCKED", reviewers: []string{"dev"}, opened: 121, updated: 25.1, pushes: 3, fails: "windows-path", sha: "e8b4a1c7d52f90368b1e4a7c5d2f9e30a8b6c147"},
		},
		merges: []mergeSpec{
			{710, "Print the plan before the first shard starts", "maria", "feat/print-plan", 4.2, 1},
			{704, "Split the lint job per package", "maria", "refactor/lint-split", 48.8, 1},
			{703, "Stop a shard when its budget is spent", "dev", "feat/shard-budget", 70.5, 1},
			{696, "Keep the order of the shards in the report", "sam", "fix/report-order", 146.4, 1},
			{693, "Read the timings of the last ten runs", "maria", "feat/ten-timings", 172.9, 1},
			{690, "Fail when a report has no tests", "dev", "fix/empty-report", 215.8, 2},
			{684, "Balance by measured time", "maria", "feat/balance-time", 268.1, 2},
			{681, "Write one report per shard", "sam", "feat/report-shard", 316.7, 1},
		},
		tried: map[int]string{690: "plan-order", 684: "unused-shard"},
		ids:   map[string]int64{"9f3c2ab41d7e0c5b8a61f4d92e7b30c1a5d8e6f2/lint": 50322554390, "1a7e5d3c9b2f4081736ce5da4b90f812c3d7a6e5/ci": 50322550471},
		closed: []prSpec{
			{number: 698, title: "Drop the unused coverage upload", author: "lee", branch: "chore/coverage-drop", review: "REVIEW_REQUIRED", merge: "UNKNOWN", opened: 126, updated: 97.1, pushes: 1, sha: "3b9c7e1a5d8f20466c4b8e2a9d7f1c30e5a8b642"},
		},
	}
}

func vxc() repoSpec {
	build := job("go build ./cmd/vxc", 48, golang(14)...)
	build.name = "build"
	oses := build.matrix([]string{"ubuntu-latest", "windows-latest", "macos-latest"}, []float64{1, 1.9, 1.3}, "Run go build ./cmd/vxc")
	oses[1].labels, oses[2].labels = []string{"windows-latest"}, []string{"macos-latest"}
	test := job("go test ./...", 205, golang(14)...).needing("build (ubuntu-latest)")
	test.name = "test"
	golden := job("go test ./internal/golden", 164, golang(14)...).needing("build (ubuntu-latest)")
	golden.name = "golden"
	lint := job("vxlint ./...", 41, golang(14)...)
	lint.name = "lint"
	return repoSpec{
		name: "vxc",
		workflows: []workflowSpec{
			{name: "ci", number: 2318, on: "all", drift: rampSince(6, 0.78), jobs: jobs(lint, oses, test.matrix([]string{"1", "2", "3", "4"}, []float64{1.02, 0.94, 1.05, 0.98}, "Run go test ./..."), golden)},
		},
		causes: []causeSpec{
			{id: "golden-drift", job: "golden", step: "Run go test ./internal/golden", on: "pr", from: 13, to: 0.2, rate: 0.14, log: goTest("versatile-sh/vxc/internal/golden", "TestGolden/unused_params", "golden_test.go:58", "report differs from testdata/unused_params.golden at line 14")},
			{id: "windows-lock", job: "build (windows-latest)", step: "Run go build ./cmd/vxc", on: "pr", from: 8.5, to: 7, rate: 0.8, log: []string{"# github.com/versatile-sh/vxc/internal/lock", `internal\lock\lock_windows.go:23:15: undefined: windows.LockFileEx`}},
			{id: "runner-lost", job: "build (macos-latest)", step: "Run go build ./cmd/vxc", on: "pr", from: 3.4, to: 0.5, rate: 0.1, main: []int{1191}, log: runnerLost},
		},
		prs: []prSpec{
			{number: 1204, title: "Report the package that made a rule slow", author: "noor", branch: "feat/slow-rule", state: "open", review: "APPROVED", merge: "CLEAN", approved: []string{"dev", "kim"}, opened: 20.4, updated: 3.1, pushes: 2},
			{number: 1201, title: "Read the cache before the first package", author: "kim", branch: "perf/early-cache", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"noor", "dev"}, opened: 47.5, updated: 21.2, pushes: 3},
			{number: 1196, title: "New rule for unused parameters", author: "dev", branch: "feat/unused-params", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"noor"}, opened: 92.4, updated: 5.6, pushes: 4, fails: "golden-drift"},
			{number: 1188, title: "Bump golang.org/x/tools from 0.41.0 to 0.42.0", author: "dependabot[bot]", branch: "dependabot/go/x-tools-0.42.0", state: "open", review: "REVIEW_REQUIRED", merge: "BEHIND", opened: 146, updated: 146, pushes: 1, labels: []string{"dependencies"}},
		},
		merges: []mergeSpec{
			{1203, "Share the type check between two rules", "noor", "perf/shared-types", 1.3, 1},
			{1200, "Load packages in batches", "kim", "perf/batches", 22.8, 2},
			{1198, "Print the rule name before the message", "dev", "feat/rule-name", 29.7, 1},
			{1195, "Skip generated files by default", "noor", "feat/skip-generated", 50.2, 2},
			{1191, "Lock the cache on Windows", "kim", "fix/windows-lock", 168.4, 3},
			{1187, "Keep one worker for each core", "dev", "perf/one-worker", 194.3, 2},
			{1184, "Fix the column of a multi line report", "noor", "fix/column", 223.5, 2},
			{1180, "Cache the module graph", "kim", "perf/module-graph", 241.9, 2},
			{1177, "Read the config once", "dev", "perf/read-once", 266.8, 1},
			{1173, "Golden files for the new reporter", "noor", "test/golden-reporter", 314.2, 2},
		},
		tried:   map[int]string{1184: "golden-drift", 1180: "golden-drift", 1173: "windows-lock"},
		nightly: []float64{12.7, 84.7, 156.7, 252.7},
	}
}

func mitoshi() repoSpec {
	goJob := job("go test -race ./...", 412, golang(18)...)
	goJob.name = "go"
	goJob = goJob.sampled(4, 93, 61)
	web := job("npx vp test run", 96, with(node(38), stepSpec{"Run npx tsc --noEmit", 31}, stepSpec{"Run npx vp lint", 22})...)
	web.name = "web"
	layout := job("npx playwright test", 390, with(node(38), stepSpec{"Restore the browser cache", 34})...).needing("web").limited(20)
	layout.name = "layout"
	light := job("node scripts/lighthouse.mjs", 118, node(38)...).needing("web")
	light.name = "lighthouse"
	sec := job("govulncheck ./...", 44, golang(18)...)
	sec.name = "security"
	return repoSpec{
		name: "mitoshi",
		workflows: []workflowSpec{
			{name: "ci", number: 861, on: "all", drift: steady, jobs: jobs(goJob, web, sec, layout.matrix([]string{"1/3", "2/3", "3/3"}, []float64{0.72, 1.62, 0.7}, "Run npx playwright test"), light)},
		},
		causes: []causeSpec{
			registryOutage("web"),
			{id: "layout-gap", job: "web", step: "Run npx vp test run", on: "pr", from: 6, to: 0.5, rate: 0.2, log: vitest("src/features/runs/RunLines.test.tsx", "64", "run lines > keep the name whole at 390 px", "expected 'chore/cache-the-module…' to be 'chore/cache-the-module-downloads'")},
			{id: "type-window", job: "web", step: "Run npx tsc --noEmit", on: "pr", from: 11, to: 1.2, rate: 0.14, log: []string{"src/features/cost/derive.ts(48,17): error TS2345: Argument of type 'number | null' is not assignable to parameter of type 'number'.", "  Type 'null' is not assignable to type 'number'."}},
			{id: "poller-race", job: "go", step: "Run go test -race ./...", on: "pr", from: 14, to: 1, rate: 0.12, flaky: true, main: []int{386}, nights: []float64{277.1}, log: goTest("versatile-sh/mitoshi/internal/live", "TestPollerStopsWithItsContext", "live_test.go:402", "the loop still ran 200 ms after the context ended")},
		},
		prs: []prSpec{
			{number: 396, title: "Charts that move with the data", author: "ana", branch: "feat/moving-charts", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"tom"}, opened: 5.8, updated: 0.14, pushes: 3},
			{number: 392, title: "Follow a repository from the menu", author: "tom", branch: "feat/follow-menu", state: "open", review: "APPROVED", merge: "BEHIND", approved: []string{"ana"}, opened: 44.1, updated: 19.8, pushes: 2},
			{number: 388, title: "Keep the address of a filter", author: "ines", branch: "fix/filter-address", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"ana"}, opened: 69.2, updated: 6.9, pushes: 3, fails: "layout-gap"},
			{number: 381, title: "Try a denser table", author: "tom", branch: "spike/dense-table", state: "open", draft: true, review: "REVIEW_REQUIRED", merge: "DRAFT", opened: 122, updated: 71.4, pushes: 2},
		},
		merges: []mergeSpec{
			{394, "Say how much of the range was read", "ines", "feat/coverage-line", 3.4, 2},
			{391, "Read only what is on the screen", "tom", "perf/on-screen", 25.6, 2},
			{389, "One scroll for each screen", "ana", "fix/one-scroll", 47.4, 3},
			{386, "Whole names on a phone", "ines", "fix/whole-names", 74.5, 2},
			{383, "Save the range in the address", "tom", "feat/range-address", 119.6, 2},
			{379, "Alert when a budget is spent", "ana", "feat/budget-alert", 171.3, 2},
			{374, "Group the same failure of two jobs", "ines", "feat/group-failures", 217.7, 1},
			{370, "Export the runs as CSV", "tom", "feat/runs-csv", 245.2, 2},
			{366, "Keep the menu short", "ana", "refactor/short-menu", 290.4, 2},
		},
		tried:   map[int]string{379: "layout-gap", 370: "type-window", 366: "layout-gap"},
		nightly: []float64{13.1, 37.1, 61.1, 85.1, 109.1, 181.1, 205.1, 229.1, 253.1, 277.1, 325.1},
	}
}

func shinsoku() repoSpec {
	check := job("go vet ./...", 24, golang(16)...)
	check.name = "check"
	test := job("go test ./...", 88, golang(16)...)
	test.name = "test"
	bench := job("go test -bench . ./bench", 236, golang(4)...).needing("test").at("self-hosted", "linux", "bench-01")
	bench.name = "bench"
	return repoSpec{
		name:      "shinsoku",
		workflows: []workflowSpec{{name: "ci", number: 512, on: "all", drift: steady, jobs: jobs(check, test, bench)}},
		causes: []causeSpec{
			{id: "cold-budget", job: "bench", step: "Run go test -bench . ./bench", on: "pr", from: 5, to: 3, rate: 0.7, log: goTest("versatile-sh/shinsoku/bench", "TestBudget/cold_build", "budget_test.go:39", "the cold build took 1.42s, the budget is 1.30s")},
		},
		prs: []prSpec{
			{number: 218, title: "Start two workers before the plan ends", author: "kim", branch: "perf/early-workers", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"dev"}, opened: 27.9, updated: 23.1, pushes: 2},
		},
		merges: []mergeSpec{
			{216, "Hash the inputs in one pass", "kim", "perf/one-pass", 51.7, 2},
			{213, "Keep the cold build inside its budget", "dev", "perf/cold-budget", 76.9, 3},
			{209, "Fixtures of three real repositories", "kim", "test/real-fixtures", 169.5, 2},
			{205, "Print the time of each target", "dev", "feat/target-time", 242.6, 1},
			{202, "Remove the second lock", "kim", "perf/second-lock", 292.8, 1},
		},
		nightly: []float64{12.2, 36.2, 60.2, 84.2, 156.2, 180.2, 204.2, 228.2, 252.2},
	}
}

func webShop() repoSpec {
	install := job("npm run build:icons", 6, node(74)...)
	install.name = "install"
	lint := job("npm run lint", 58, node(74)...)
	lint.name = "lint"
	types := job("npx tsc --noEmit", 66, node(74)...)
	types.name = "typecheck"
	unit := job("npm test", 148, node(74)...).needing("install")
	unit.name = "unit"
	build := job("npm run build", 162, node(74)...).needing("install").sampled(4, 71, 58)
	build.name = "build"
	browser := job("npm run test:browser", 300, with(node(74), stepSpec{"Run npx playwright install --with-deps", 46})...).needing("build").at("ubuntu-latest-8-cores").limited(25).sampled(8, 17, 34)
	browser.name = "browser"
	preview := job("npm run deploy:preview", 52, node(74)...).needing("build")
	preview.name = "preview"
	return repoSpec{
		name: "web-shop",
		workflows: []workflowSpec{
			{name: "ci", number: 3406, on: "all", drift: rampSince(4.5, 1.08), jobs: jobs(install, lint, types, unit.matrix([]string{"1/3", "2/3", "3/3"}, []float64{0.94, 1.08, 0.98}, "Run npm test"), build, browser.matrix([]string{"1/4", "2/4", "3/4", "4/4"}, []float64{0.66, 0.7, 1.98, 0.66}, "Run npm run test:browser"), preview)},
		},
		causes: []causeSpec{
			{id: "checkout-total", job: "unit (2/3)", step: "Run npm test", on: "none", main: []int{2292, 2293}, log: jest("src/checkout/total.test.ts", "48", "Checkout", "applies the discount before the tax", "8400", "9000")},
			registryOutage("install"),
			{id: "cart-reload", job: "browser (3/4)", step: "Run npm run test:browser", on: "pr", from: 14, to: 0.6, rate: 0.24, flaky: true, main: []int{2290, 2276}, nights: []float64{230.2, 278.2}, log: jestTimeout("browser/cart.test.ts", "31", "Cart page", "keeps the items after a reload")},
			{id: "address-form", job: "browser (1/4)", step: "Run npm run test:browser", on: "pr", from: 6.2, to: 1.8, rate: 0.35, log: jestTimeout("browser/address.test.ts", "72", "Address form", "suggests the street while typing")},
			{id: "currency-prop", job: "typecheck", step: "Run npx tsc --noEmit", on: "pr", from: 10, to: 0.4, rate: 0.1, log: []string{"src/cart/Line.tsx(22,9): error TS2741: Property 'currency' is missing in type '{ amount: number; }' but required in type 'PriceProps'."}},
			{id: "unused-discount", job: "lint", step: "Run npm run lint", on: "pr", from: 12, to: 1, rate: 0.1, log: eslint("src/checkout/total.ts", "14:9", "'discount' is assigned a value but never used", "@typescript-eslint/no-unused-vars")},
		},
		prs: []prSpec{
			{number: 2291, title: "Pay with a saved card", author: "omar", branch: "feat/saved-card", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"maria", "ines"}, opened: 29.4, updated: 0.21, pushes: 4},
			{number: 2288, title: "Show the delivery day before the payment", author: "maria", branch: "feat/delivery-day", state: "open", review: "APPROVED", merge: "BEHIND", approved: []string{"omar"}, opened: 53.2, updated: 22.4, pushes: 3},
			{number: 2284, title: "Suggest the street while typing", author: "ines", branch: "feat/street", state: "open", review: "CHANGES_REQUESTED", merge: "BLOCKED", reviewers: []string{"maria"}, opened: 98.6, updated: 45.3, pushes: 4, fails: "address-form"},
			{number: 2279, title: "Bump next from 16.2.1 to 16.3.0", author: "dependabot[bot]", branch: "dependabot/npm/next-16.3.0", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", opened: 124, updated: 124, pushes: 1, fails: "currency-prop", labels: []string{"dependencies"}},
			{number: 2271, title: "New product page", author: "omar", branch: "feat/product-page", state: "open", draft: true, review: "REVIEW_REQUIRED", merge: "DRAFT", opened: 218, updated: 27.6, pushes: 5},
		},
		merges: []mergeSpec{
			{2293, "Read the tax from the order", "ines", "fix/tax-of-order", 2.4, 1},
			{2292, "Round the discount after the tax", "ines", "fix/discount", 6.6, 1},
			{2290, "Faster images on the home page", "omar", "perf/home-images", 24.7, 1},
			{2287, "Keep the basket when the session ends", "maria", "feat/keep-basket", 49.6, 1},
			{2285, "Read the stock from the orders service", "omar", "feat/stock-service", 73.8, 1},
			{2281, "Translate the receipt", "ines", "feat/receipt", 121.7, 1},
			{2276, "Smaller bundle for the search", "maria", "perf/search-bundle", 173.4, 2},
			{2272, "Remove the old banner", "omar", "chore/old-banner", 216.3, 2},
			{2263, "Fix the price of a bundle", "maria", "fix/bundle-price", 291.2, 2},
		},
		tried:   map[int]string{2272: "unused-discount", 2263: "currency-prop"},
		nightly: []float64{14.2, 38.2, 62.2, 86.2, 110.2, 182.2, 206.2, 230.2, 254.2, 278.2, 326.2},
	}
}

func ordersAPI() repoSpec {
	build := job("go build ./...", 54, golang(23)...)
	build.name = "build"
	unit := job("go test ./...", 116, golang(23)...)
	unit.name = "unit"
	integration := job("go test -tags integration ./...", 318, with(golang(23), stepSpec{"Run docker compose up --wait", 41})...).needing("build").sampled(4, 64, 93).limited(12)
	integration.name = "integration"
	contract := job("go test ./contract", 72, golang(23)...).needing("build")
	contract.name = "contract"
	image := job("docker build .", 133, stepSpec{"Set up Docker Buildx", 12}).needing("build")
	image.name = "image"
	publish := job("docker push ghcr.io/versatile-sh/orders-api", 46, stepSpec{"Set up Docker Buildx", 12}, stepSpec{"Run docker build .", 128})
	publish.name = "publish"
	return repoSpec{
		name: "orders-api",
		workflows: []workflowSpec{
			{name: "ci", number: 1874, on: "all", drift: rampSince(4.2, 1.34), jobs: jobs(build, unit, integration.matrix([]string{"postgres-16", "postgres-17"}, []float64{0.92, 1.06}, "Run go test -tags integration ./..."), contract, image)},
			{name: "release", number: 96, on: "release", drift: steady, jobs: jobs(publish)},
		},
		causes: []causeSpec{
			{id: "stock-race", job: "integration (postgres-17)", step: "Run go test -tags integration ./...", on: "pr", from: 9, to: 0.3, rate: 0.24, flaky: true, main: []int{838}, nights: []float64{252.4}, log: goTest("versatile-sh/orders-api/internal/stock", "TestReserveStock", "reserve_test.go:88", "reserved 11 units, want 10")},
			{id: "refund-timeout", job: "integration (postgres-16)", step: "Run go test -tags integration ./...", on: "pr", from: 4.2, to: 0.1, rate: 0.3, main: []int{841}, log: goTest("versatile-sh/orders-api/internal/refund", "TestRefundClosesTheOrder", "refund_test.go:131", "the order is still open after 5s")},
			{id: "pull-limit", job: "integration (postgres-17)", step: "Run docker compose up --wait", on: "any", from: 8.3, to: 7.2, rate: 0.7, log: pullLimit},
			{id: "money-round", job: "build", step: "Run go build ./...", on: "pr", from: 11.5, to: 2.4, rate: 0.12, log: []string{"# github.com/versatile-sh/orders-api/internal/orders", "internal/orders/total.go:41:12: undefined: money.Round"}},
			{id: "registry-denied", job: "publish", step: "Run docker push ghcr.io/versatile-sh/orders-api", on: "release", from: 3.2, to: 1.4, rate: 1, log: []string{"The push refers to repository [ghcr.io/versatile-sh/orders-api]", "denied: permission_denied: write_package"}},
		},
		prs: []prSpec{
			{number: 846, title: "Refund a part of an order", author: "sam", branch: "feat/partial-refund", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"omar"}, opened: 26.8, updated: 2.7, pushes: 3, fails: "refund-timeout"},
			{number: 843, title: "Close an order after thirty days", author: "omar", branch: "feat/close-orders", state: "open", review: "APPROVED", merge: "CLEAN", approved: []string{"sam"}, opened: 51.9, updated: 4.6, pushes: 3},
			{number: 839, title: "Index the orders by customer", author: "noor", branch: "perf/customer-index", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"sam", "omar"}, opened: 118.5, updated: 48.1, pushes: 2},
		},
		merges: []mergeSpec{
			{844, "Answer the stock in one query", "noor", "perf/stock-query", 7.4, 2},
			{841, "Test with two versions of the database", "sam", "test/two-databases", 100.8, 2},
			{838, "Send the order events in batches", "omar", "perf/event-batches", 122.6, 2},
			{835, "Reserve the stock before the payment", "noor", "feat/reserve-stock", 170.7, 3},
			{831, "Say why an order was refused", "sam", "feat/refusal", 197.5, 1},
			{827, "Retry the payment callback", "omar", "fix/payment-callback", 222.1, 2},
			{824, "Drop the second address", "noor", "refactor/address", 265.9, 1},
			{820, "Round the totals once", "sam", "fix/round-once", 293.7, 2},
		},
		tried:    map[int]string{835: "money-round", 827: "stock-race", 820: "money-round"},
		nightly:  []float64{12.4, 36.4, 60.4, 84.4, 108.4, 180.4, 204.4, 228.4, 252.4, 276.4, 324.4},
		releases: []float64{34.5, 73.1, 170.2, 314.6},
	}
}

func designKit() repoSpec {
	lint := job("npm run lint", 34, node(41)...)
	lint.name = "lint"
	types := job("npx tsc --noEmit", 28, node(41)...)
	types.name = "typecheck"
	test := job("npx vitest run", 73, node(41)...)
	test.name = "test"
	visual := job("npm run test:visual", 187, with(node(41), stepSpec{"Run npx playwright install --with-deps", 44})...).needing("test")
	visual.name = "visual"
	size := job("npm run size", 26, node(41)...).needing("test")
	size.name = "bundle-size"
	publish := job("npm publish", 14, node(41)...)
	publish.name = "publish"
	return repoSpec{
		name: "design-kit",
		workflows: []workflowSpec{
			{name: "ci", number: 702, on: "all", drift: steady, jobs: jobs(lint, types, test, visual, size)},
			{name: "release", number: 58, on: "release", drift: steady, jobs: jobs(publish)},
		},
		causes: []causeSpec{
			registryOutage("lint", 426),
			{id: "label-control", job: "lint", step: "Run npm run lint", on: "pr", from: 9, to: 0.6, rate: 0.3, log: eslint("src/field/Field.tsx", "27:7", "A form label must be associated with a control", "jsx-a11y/label-has-associated-control")},
			{id: "button-markup", job: "test", step: "Run npx vitest run", on: "pr", from: 7, to: 1, rate: 0.16, log: vitest("src/button/Button.test.tsx", "19", "Button > matches the stored markup", "expected '<button class=\"btn btn-m\">' to match the stored snapshot")},
			{id: "token-empty", job: "publish", step: "Run npm publish", on: "release", from: 6, to: 4.5, rate: 1, log: []string{"##[error]Input required and not supplied: NODE_AUTH_TOKEN"}},
		},
		prs: []prSpec{
			{number: 431, title: "A date field that reads the keyboard", author: "ines", branch: "feat/date-field", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"tom"}, opened: 46.6, updated: 5.2, pushes: 3, fails: "label-control"},
			{number: 428, title: "Darker border in the dark theme", author: "tom", branch: "fix/dark-border", state: "open", review: "APPROVED", merge: "CLEAN", approved: []string{"ines"}, opened: 28.3, updated: 23.6, pushes: 1},
		},
		merges: []mergeSpec{
			{430, "One token for the focus ring", "tom", "refactor/focus-ring", 27.4, 1},
			{426, "Smaller icons in a dense table", "ines", "feat/dense-icons", 73.3, 2},
			{423, "Keep the focus in a dialog", "ana", "fix/dialog-focus", 147.8, 2},
			{419, "Drop the old colours", "tom", "chore/old-colours", 195.1, 1},
			{415, "Button with a menu", "ines", "feat/button-menu", 246.8, 2},
			{412, "Name every icon", "ana", "docs/icon-names", 317.5, 2},
		},
		tried:    map[int]string{423: "button-markup", 415: "label-control", 412: "button-markup"},
		releases: []float64{74.6, 122.3, 246.1},
	}
}

func mobileApp() repoSpec {
	lint := job("npm run lint", 44, node(62)...)
	lint.name = "lint"
	unit := job("npm test", 104, node(62)...)
	unit.name = "unit"
	android := job("./gradlew assembleRelease", 512, with(node(62), stepSpec{"Set up JDK 21", 24}, stepSpec{"Restore the Gradle cache", 71})...).needing("unit").sampled(4, 88, 95)
	android.name = "build-android"
	ios := job("xcodebuild build", 604, with(node(74), stepSpec{"Install the pods", 148})...).needing("unit").at("macos-latest")
	ios.name = "build-ios"
	screens := job("xcodebuild test", 910, with(node(74), stepSpec{"Install the pods", 148})...).needing("unit").at("macos-latest").limited(30)
	screens.name = "screens"
	sign := job("fastlane release", 420, stepSpec{"Install the pods", 148}).at("macos-latest")
	sign.name = "sign"
	return repoSpec{
		name: "mobile-app",
		workflows: []workflowSpec{
			{name: "ci", number: 947, on: "all", drift: steady, jobs: jobs(lint, unit, android, ios, screens.matrix([]string{"phone", "tablet"}, []float64{1.25, 0.8}, "Run xcodebuild test"))},
			{name: "release", number: 41, on: "release", drift: steady, jobs: jobs(sign)},
		},
		causes: []causeSpec{
			registryOutage("lint"),
			{id: "simulator-hang", job: "screens (phone)", step: "Run xcodebuild test", on: "any", from: 10, to: 1, rate: 0.22, ends: "timed_out", log: []string{"Test Suite 'CheckoutScreens' started", "Waiting for the simulator to become idle", "##[error]The job running on runner GitHub Actions 41 has exceeded the maximum execution time of 30 minutes."}},
			{id: "gradle-memory", job: "build-android", step: "Run ./gradlew assembleRelease", on: "any", from: 12, to: 0.4, rate: 0.14, log: outOfMemory},
			{id: "derived-data", job: "build-ios", step: "Run xcodebuild build", on: "any", from: 5.4, to: 3.6, rate: 0.35, log: diskFull},
			{id: "store-key", job: "sign", step: "Run fastlane release", on: "release", from: 2.5, to: 1.8, rate: 1, log: []string{"Uploading the build to the store", "error: Bad credentials"}},
		},
		prs: []prSpec{
			{number: 588, title: "Open an order from a notification", author: "kim", branch: "feat/open-order", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"omar"}, opened: 22.6, updated: 1.4, pushes: 2},
			{number: 583, title: "Scan the code of a coupon", author: "omar", branch: "feat/coupon-scan", state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"kim"}, opened: 95.8, updated: 24.3, pushes: 2, fails: "simulator-hang"},
		},
		merges: []mergeSpec{
			{586, "Keep the basket without a network", "kim", "feat/offline-basket", 28.1, 2},
			{581, "Smaller images in the list", "omar", "perf/list-images", 97.4, 1},
			{577, "Dark theme for the receipt", "kim", "feat/dark-receipt", 172.2, 2},
			{572, "Ask once for the notifications", "omar", "fix/ask-once", 240.7, 2},
			{568, "New launch screen", "kim", "feat/launch-screen", 315.9, 1},
		},
		tried:    map[int]string{577: "gradle-memory", 572: "simulator-hang"},
		releases: []float64{52.3, 239.4},
	}
}

func docsSite() repoSpec {
	build := job("npm run build", 47, node(29)...)
	build.name = "build"
	links := job("npm run check:links", 33, node(29)...).needing("build")
	links.name = "links"
	return repoSpec{
		name:      "docs-site",
		workflows: []workflowSpec{{name: "pages", number: 288, on: "all", drift: steady, jobs: jobs(build, links)}},
		merges: []mergeSpec{
			{164, "How to read a queue chart", "ana", "docs/queue-chart", 50.9, 1},
			{161, "Fix three broken links", "tom", "fix/links", 146.9, 1},
			{158, "A page for the first run", "ana", "docs/first-run", 218.9, 2},
			{155, "Update the install steps", "tom", "docs/install", 316.1, 1},
		},
	}
}

func causeOf(r repoSpec, id string) *causeSpec {
	i := slices.IndexFunc(r.causes, func(c causeSpec) bool { return c.id == id })
	if i < 0 {
		return nil
	}
	return &r.causes[i]
}
