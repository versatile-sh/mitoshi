package detect_test

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/detect"
)

func TestTheKindOfAStepIsReadFromTheWordsOfItsName(t *testing.T) {
	t.Parallel()
	for kind, names := range map[string][]string{
		detect.KindCheckout: {"Run actions/checkout@abc", "Post Run actions/checkout@abc", "Check out the code"},
		detect.KindCache:    {"Post Run actions/cache@abc", "Restore the caches", "Run actions/cache/restore@v4", "Save the test cache"},
		detect.KindUpload:   {"Upload artifact", "Upload the test results", "Download the build artifacts", "Run actions/upload-artifact@v7", "Send it to TestFlight"},
		detect.KindSetup:    {"Run actions/setup-go@abc", "Set up Go", "Set up the test database", "Run jdx/mise-action@138657d3802327733c2c415677eb495ff96a46ca", "Run dtolnay/rust-toolchain@stable", "Initialize containers"},
		detect.KindInstall:  {"Install dependencies", "Run npm ci", "Run yarn", "Run pnpm install --frozen-lockfile", "Run go mod download", "Install Playwright browsers", "Run ./.github/actions/packages", "Run sudo apt-get update"},
		detect.KindLint: {
			"Run golangci-lint", "Run npx eslint .", "Run actionlint", "Run go vet ./...", "Check formatting", "Run npx prettier --check .", "Run npx tsc --noEmit", "Typecheck",
			"Run mise run semgrep", "Run tools/licence-check.sh", "Known vulnerabilities", "Run govulncheck ./...", "Run tools/gate/pins.sh", "Run npm run check:links",
			"Run github/codeql-action/analyze@536ab0cf61cdc964bbc218ac93b5274e7c297b2c", "Perform CodeQL Analysis",
		},
		detect.KindTest: {
			"Run unit tests", "Run go test -race ./...", "Run test shard 2", "Run the shard", "Plan, then run shard 0 of 3", "One shard", "Three shards on one machine", "Run pnpm test", "Run yarn test --ci",
			"Cypress fixture", "npx cypress run", "Run npx playwright test", "Run npx vitest run", "Run ./gradlew testDebugUnitTest", "Measure", "Measure part 0 of 6", "Run ./.github/actions/lhci", "Run node scripts/lighthouse.mjs",
			"Run the e2e suite", "Benchmarks", "Run pytest -q", "Unittests", "Run ./action/vxtest",
		},
		detect.KindBuild: {
			"Build binary", "Build vtc from this commit, outside the cache it saves", "Run go build ./...", "Run pnpm build", "Run ./gradlew assembleRelease", "Run make", "Run docker build --cache-from type=gha .", "Compile the tests",
		},
		detect.KindOther: {
			"Set up job", "Complete job", "Stop containers", "Layout integrity", "Run ./.github/actions/shinsoku", "Run docker compose up --wait", "Run npm run deploy:preview", "Run yarn deploy", "Pull the latest image",
			"Attest the provenance", "Find the fastest mirror", "Write the trace", "Choose what runs", "", "Run echo -- --cache",
		},
	} {
		for _, name := range names {
			if got := detect.StepKind(name); got != kind {
				t.Errorf("StepKind(%q) = %s, want %s", name, got, kind)
			}
		}
	}
}

func BenchmarkStepKind(b *testing.B) {
	for b.Loop() {
		detect.StepKind("Run versatile-sh/mitoshi/action@e8136046c3ef62236de1595d06c4c3f3cf40c0d8")
	}
}
