package main

import (
	"embed"
	"strings"
)

const (
	shopName     = "web-shop"
	shopRepo     = owner + shopName
	savedCard    = "feat/saved-card"
	savedCardRun = 50322593997

	browserTests = "Run the browser tests"
	unitTests    = "Run the unit tests"
	apiTests     = "Run the API tests"
	checkOthers  = "Check the other jobs"
)

//go:embed shop vtc
var told embed.FS

func shopText(name string) string { return textOf("shop/" + name) }

func textOf(name string) string {
	text, err := told.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(text)
}

func shopPatches() []patch {
	var out []patch
	for _, section := range strings.Split("\n"+shopText("pull/files.txt"), "\n== ")[1:] {
		head, text, _ := strings.Cut(strings.TrimSuffix(section, "\n"), "\n")
		how, file, _ := strings.Cut(head, " ")
		out = append(out, patch{file: file, text: text, added: how == "added"})
	}
	return out
}

func shopJob(id, name string, waits float64, steps ...stepSpec) jobSpec {
	return jobSpec{id: id, name: name, labels: []string{"ubuntu-latest"}, steps: steps, waits: waits, always: []string{"Save the report"}}
}

func shopJobs() []jobSpec {
	begin := func(code, setup float64) []stepSpec {
		return []stepSpec{{"Set up job", 2}, {"Get the code", code}, {"Set up Node", setup}}
	}
	restored := func(more ...stepSpec) []stepSpec {
		return with(with(begin(3, 4), stepSpec{"Restore packages", 6}), more...)
	}
	list := []jobSpec{
		shopJob("install", "Install", 6, with(begin(4, 5), stepSpec{"Install packages", 58}, stepSpec{"Save the cache", 2}, stepSpec{"Complete job", 1})...),
		shopJob("lint", "Lint", 4, restored(stepSpec{"Run the linter", 35}, stepSpec{"Complete job", 2})...).needing("Install").sampled(4, 41, 38),
		shopJob("types", "Type check", 5, restored(stepSpec{"Check the types", 47}, stepSpec{"Complete job", 2})...).needing("Install").sampled(4, 38, 44),
		shopJob("unit", "Unit tests", 4, restored(stepSpec{unitTests, 148}, stepSpec{"Save the report", 2}, stepSpec{"Complete job", 1})...).needing("Install").sampled(4, 88, 52),
		shopJob("build", "Build", 6, restored(stepSpec{"Build the shop", 114}, stepSpec{"Save the build", 8}, stepSpec{"Complete job", 1})...).needing("Install").sampled(4, 76, 58),
		shopJob("api", "API tests", 41, restored(stepSpec{"Start the database", 21}, stepSpec{apiTests, 146}, stepSpec{"Save the report", 2}, stepSpec{"Complete job", 1})...).needing("Build").sampled(4, 37, 41),
		shopJob("image", "Docker image", 8, stepSpec{"Set up job", 2}, stepSpec{"Get the code", 3}, stepSpec{"Set up Docker", 9}, stepSpec{"Build the image", 129}, stepSpec{"Save the image", 7}, stepSpec{"Complete job", 1}).needing("Build").sampled(4, 54, 47),
		shopJob("browser", "Browser tests", 5, with(begin(5, 4), stepSpec{"Install packages", 61}, stepSpec{"Install the browser", 33}, stepSpec{"Start the shop", 11}, stepSpec{browserTests, 583}, stepSpec{"Save the report", 8}, stepSpec{"Complete job", 1})...).needing("Build").limited(25).sampled(4, 27, 36),
		shopJob("preview", "Deploy preview", 4, stepSpec{"Set up job", 2}, stepSpec{"Get the code", 3}, stepSpec{"Get the build", 4}, stepSpec{"Deploy the preview", 46}, stepSpec{"Complete job", 1}).needing("Browser tests", "API tests", "Docker image"),
	}
	last := shopJob("checks", "All checks", 3, stepSpec{"Set up job", 2}, stepSpec{checkOthers, 3}, stepSpec{"Complete job", 1})
	last.gate = checkOthers
	for _, j := range list {
		last.needs = append(last.needs, j.name)
	}
	return append(list, last)
}

func webShop() repoSpec {
	return repoSpec{
		name: shopName,
		workflows: []workflowSpec{
			{name: "ci", number: toldNumber, on: "all", drift: rampSince(4.5, 1.04), jobs: shopJobs(), text: shopText("ci.yml"), log: shopLog},
		},
		causes: []causeSpec{
			{id: "declined-card", job: "Browser tests", step: browserTests, on: "none", browser: declinedCard},
			{id: "checkout-total", job: "Unit tests", step: unitTests, on: "none", main: []int{2292}, log: jest("src/basket/total.test.ts", "48", "Total", "takes the discount before the tax", "8400", "9000")},
			{id: "registry-reset", job: "Install", step: "Install packages", on: "any", from: 3.14, to: 2.98, rate: 0.95, log: registryReset},
			{id: "cart-reload", job: "Browser tests", step: browserTests, on: "pr", from: 14, to: 0.6, rate: 0.24, flaky: true, main: []int{2290, 2276}, nights: []float64{230.2, 278.2}, browser: brokenBy("cart-reload", "Basket › keeps the products after a reload")},
			{id: "address-form", job: "Browser tests", step: browserTests, on: "pr", from: 6.2, to: 1.8, rate: 0.35, browser: brokenBy("address-form", "Addresses › suggests the street while typing")},
			{id: "currency-prop", job: "Type check", step: "Check the types", on: "pr", from: 10, to: 0.4, rate: 0.1, log: []string{"src/basket/Line.tsx(22,9): error TS2741: Property 'currency' is missing in type '{ amount: number; }' but required in type 'PriceProps'."}},
			{id: "unused-discount", job: "Lint", step: "Run the linter", on: "pr", from: 12, to: 1, rate: 0.1, log: eslint("src/basket/total.ts", "14:9", "'discount' is assigned a value but never used", "@typescript-eslint/no-unused-vars")},
		},
		prs: []prSpec{
			{number: 2301, title: "Pay with a saved card", author: "ines", branch: savedCard, state: "open", review: "REVIEW_REQUIRED", merge: "BLOCKED", reviewers: []string{"maria", "omar"}, opened: 27.2, updated: 0.06, pushed: 1160.0 / 3600, pushes: 4, fails: "declined-card", exact: true, subjects: []string{"Test the payment with a saved card", "Ask only for the security code", "Look up the number of a saved card in the payment service", "List the saved cards in the checkout"}, body: shopText("pull/body.md"), patches: shopPatches()},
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
		ids:     map[string]int64{shaOf(shopRepo, savedCard, "0") + "/ci": savedCardRun},
		nightly: []float64{14.2, 38.2, 62.2, 86.2, 110.2, 182.2, 206.2, 230.2, 254.2, 278.2, 326.2},
	}
}
