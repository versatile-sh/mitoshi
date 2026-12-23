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
`postgres` (the pinned Postgres image on a free port, removed on exit), `keycloak`, `reproducible`, `web`, `build`,
`layout-integrity`, `lighthouse-portal` (built binary on a free port, not the Docker image) and `lighthouse-site`. Jobs run
in parallel lanes under `nice -n 19` and `taskset` on 80% of the cores (`--budget`, at most 90). Each job logs to
`.ci-local/<job>.log`; the summary prints one line per job and the exit code is 1 on any failure. It never pushes and never
touches git state.

On GitHub no check runs by itself. A maintainer puts the label `ci` on a pull request to run these jobs on it (take the
label off and put it back to run them again), or starts the workflow by hand for a branch. The jobs only read the caches;
`caches.yml` writes them, by itself after a merge that changes a lock file, a pin or an action, or by hand.

```sh
mise run ci-local -- --fast
mise run ci-local -- --only check,web
mise run ci-local -- --skip lighthouse-site
```

`--fast` skips `cross`, `reproducible` and both Lighthouse jobs. `layout-integrity` passes `PW_PORT` (a free port) and `PW_CHROMIUM`
(the system Chromium) to Playwright; `web/playwright.config.ts` must read them, otherwise the job needs port 7788 free.
Docker and Chromium must be installed. The layout tests record no trace while they pass; those that fail run once more
with a trace, which changes nothing about the result.

`keycloak` runs the server and platform tests on a shared Postgres, then sign-in and sign-out against a real Keycloak. The
second half needs a Keycloak that you started, in `MITOSHI_TEST_KEYCLOAK_URL`; without it the job says that it skipped it.
[How to start one](internal/server/testdata/keycloak/README.md).

`reproducible` builds the release archives of the last commit twice, in two folders and under two sets of settings, and compares
the digests (`tools/release/reproduce.sh`). It reads commits only: what you did not commit is not in it.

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

### The speed of the machine

Both Lighthouse jobs measure the machine with one trial run and set the CPU multiplier of the phone from its
`benchmarkIndex` (4 at 3260), so a slow runner and a fast one test the same phone (`.github/actions/lhci`).

## The sample data

`/?demo` reads static files from `web/public/demo/`. Those of the repositories, runs, pull requests, findings, logs and
the pages of Performance are written by a program, which simulates nine repositories over the weeks before a fixed
moment, reads them with the real engine and stores what the real API answers, so every total agrees with every other:

```sh
go run ./tools/demo
```

Run it again after a change of an answer it stores, and commit the files with the change. The repositories, their
workflows and what went wrong in them are in `tools/demo/fleet.go`. It never touches what is written by hand: the
browser tests, the settings, `run.json` and `run-live.json`, the pull request files of four pull requests of vtc, and the
flaky tests, the test times and the interface of all repositories (`flaky.json`, `tests/profile.json`,
`interface.json`); it writes what each of these three says of one repository. Two runs write the same bytes. What-if
answers are stored for the changes that the sample offers, since no server works them out there.

One run is told in full, for a person who opens the sample data for the first time: "Pay with a saved card" of
`web-shop`. Its jobs and their times are in `tools/demo/shop.go`; what they print, the names of the tests, the failures
and the pull request are text files in `tools/demo/shop/`; the pictures and the video are in `web/public/demo/media/shop/`.
Everything else about it, from the first failure to the caches, is what the engine reads from them. This writes the files
of one repository and the ones that count every repository, and leaves the others alone:

```sh
go run ./tools/demo -only web-shop
```

### A company of a thousand repositories

A change that reads many repositories is looked at in an invented company: 1,000 repositories in three organizations with
40 teams and 90 days of runs, most of them quiet and green, a tenth busy, a few broken for weeks, some that never ran.
This simulates it, stands in for GitHub on this machine, fills a store and starts the real server on it:

```sh
go run ./tools/bigfleet --repos 1000 --addr 127.0.0.1:7788
```

`--repos` takes any size up to 8,192, `--at` a fixed moment, so that two runs write the same store, and `--serve=false`
prints the command that starts another build on the same store. What follows `--` goes to `mitoshi serve`. The stand-in
counts what it is asked: `GET /_asked` at its address says how many requests, by kind, and `?reset` starts again.

`web/e2e/bigFleet.e2e.ts` opens the pages of that company and of one with nine repositories, and fails when a page asks
more of the server for the big one, downloads more than its bound or draws more than 20,000 elements. A page that is right
for a thousand repositories belongs in its list. It needs `go build -o built/bigfleet ./tools/bigfleet`.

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
