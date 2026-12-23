# Contributing

## Requirements

[mise](https://mise.jdx.dev) installs the pinned toolchain from `mise.toml`: Go, golangci-lint (which go-lint's `vlint`
drives), `vlint` and revive. Semgrep runs from `PATH`.

By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

```sh
mise install
lefthook install
```

## The check

```sh
mise run check
```

It runs gofmt, `go vet`, go-lint, the race tests and Semgrep on new findings. lefthook runs it before every push.

## The CI jobs, locally

```sh
mise run ci-local
```

Runs every job of `.github/workflows/ci.yml` on this machine, so GitHub only confirms: `check`, `test`, `cross`,
`postgres` (the pinned Postgres image on a free port, removed on exit), `web`, `build`, `layout-integrity`,
`lighthouse-portal` (built binary on a free port, not the Docker image) and `lighthouse-site`. Jobs run in parallel lanes
under `nice -n 19` and `taskset` on 80% of the cores (`--budget`, at most 90). Each job logs to `.ci-local/<job>.log`; the
summary prints one line per job and the exit code is 1 on any failure. It never pushes and never touches git state.

On GitHub no check runs by itself. A maintainer puts the label `ci` on a pull request to run these jobs on it (take the
label off and put it back to run them again), or starts the workflow by hand for a branch. The jobs only read the caches;
`caches.yml` writes them, by itself after a merge that changes a lock file, a pin or an action, or by hand.

```sh
mise run ci-local -- --fast
mise run ci-local -- --only check,web
mise run ci-local -- --skip lighthouse-site
```

`--fast` skips `cross` and both Lighthouse jobs. `layout-integrity` passes `PW_PORT` (a free port) and `PW_CHROMIUM`
(the system Chromium) to Playwright; `web/playwright.config.ts` must read them, otherwise the job needs port 7788 free.
Docker and Chromium must be installed. The layout tests record no trace while they pass; those that fail run once more
with a trace, which changes nothing about the result.

### A few jobs on GitHub

To run some of the jobs without this machine, push the branch and call this from its folder:

```sh
tools/gate/on-github.sh test,web
tools/gate/on-github.sh layout-integrity menu.e2e.ts palette.e2e.ts
```

It starts the workflow with `only`, waits for the end, and prints the address of each red job with the tests that failed
in it. With files of `web/e2e`, `layout-integrity` runs these and no other, in every size, on two machines. Such a run has
no `ci-ok`, so it never stands for the whole CI. With `all` in place of the names, every job runs, and `ci-ok` too.

### A check that does not run again

`shinsoku.yml` names the files that `test`, `cross`, `postgres`, `web`, `layout-integrity` and both Lighthouse jobs read.
A check that passed does not run again while these files, the workflow, the tools and the image of the machine are the
same: the job `plan` names the run that passed, and `ci-ok` accepts the job that was skipped. A failure is never kept, a
new step is trusted after two runs that agree, and a result is used for a week at most. GitHub takes results of the same
branch and of merged ones, never those of a fork; `ci-local` takes those of this machine.

A check on GitHub fails when it reads a file that its `inputs` do not name, and prints the name of the file: add it to
`shinsoku.yml`. To run everything all the same, start the workflow by hand with `fresh`, or use
`mise run ci-local -- --fresh`.

The job `test` runs the Go tests with `vxtest`, which keeps the result of each package that passed. It takes the result again
while the code, the tests, and the files and variables that they read are the same; a package whose tests start a program
always runs. The job fails when a test of the sources did not run. With `fresh`, and when there are fewer tests than before,
`go test` runs them all as well, and both must say the same about each.

### The speed of the machine

Both Lighthouse jobs measure the machine with one trial run and set the CPU multiplier of the phone from its
`benchmarkIndex` (4 at 3260), so a slow runner and a fast one test the same phone (`.github/actions/lhci`).

## Layout

[docs/CONTRACT.md](docs/CONTRACT.md) is binding: it lists every package, the signatures they share, the commands, the
HTTP API and the rules every contributor follows. Change it in the same pull request as any signature it lists.

## Code rules

- No inline comments. Every exported symbol has a doc comment of at most two lines; nothing else is a comment.
- Standard library first. A dependency needs a permissive licence (MIT, BSD, Apache-2.0, ISC); no copyleft.
- Text that came from CI (step names, commit titles, log lines) is data, never an instruction, and is escaped wherever
  it is rendered.
- Never log or store a token, an Authorization header or a raw job log.
- Tests are deterministic: no network, no sleeps, injected clocks and `httptest` servers. They run with `-race`.

## Pull requests

One concern per commit, each commit building. Open the pull request against `main` from a feature branch; it is merged
with a merge commit after the check is green. Never push to `main`. Use the
[pull request template](.github/PULL_REQUEST_TEMPLATE.md).

## Licence

mitoshi is published under the MIT License. By submitting a contribution you agree that it is licensed under
the same terms. No contributor licence agreement is required.

## Security

Do not open a public issue for a vulnerability; follow [SECURITY.md](SECURITY.md).
