# End-to-end tests

Mitoshi reads the results of Playwright and Cypress suites from the artifacts your workflow already uploads: every test with its retries, the error, the steps, screenshots, videos and traces, one lane per worker, and the history of each test across runs. Nothing is recorded by a third party and no key is needed. The bytes stay in GitHub artifacts; Mitoshi opens them when a person asks for one.

Mitoshi is an independent project. It is not affiliated with, endorsed by or sponsored by Cypress.io, Inc. or Microsoft; "Cypress" and "Playwright" name the tools the data comes from.

## Playwright

Use the blob reporter on CI. It is the only report that carries the shard number, the status of the run and the attachments together.

```ts
// playwright.config.ts
import { env } from 'node:process'
import { defineConfig } from '@playwright/test'

export default defineConfig({
  retries: env.CI ? 2 : 0,
  reporter: env.CI ? [['blob'], ['line']] : 'list',
  use: { screenshot: 'only-on-failure', video: 'retain-on-failure', trace: 'retain-on-failure' },
})
```

```yaml
strategy:
  fail-fast: false
  matrix:
    shard: [1, 2, 3]
steps:
  - uses: actions/checkout@v4
  - run: npx playwright test --shard=${{ matrix.shard }}/3
  - uses: actions/upload-artifact@v4
    if: ${{ !cancelled() }}
    with:
      name: blob-report-${{ matrix.shard }}
      path: blob-report
      retention-days: 14
```

Upload with `!cancelled()`, not only on success, or the failing shard leaves no report. A shard that leaves none is shown as missing, never as a complete run. No merge job is needed: Mitoshi joins the shards itself.

If [vtc](26-vtc.md) splits the suite, upload the whole record folder of each shard (`.vtc/playwright/<i>`) in an artifact with `playwright` in its name: the report in it does not say which shard it is, the `record.json` next to it does.

## Cypress

If [vtc](26-vtc.md) runs the suite, upload the record folder of each shard (`.vtc/spec/<i>`) in an artifact with `cypress` in its name and add nothing else: Mitoshi reads its `results.json`, which also names the shard, so a missing shard is reported.

Cypress itself writes no file that keeps the retries of a test. Without vtc, add this to the configuration: it writes one small JSON file per spec from the documented `after:spec` event, with no package to install.

```js
// cypress.config.js
const { defineConfig } = require('cypress')
const { createHash } = require('node:crypto')
const { mkdirSync, writeFileSync } = require('node:fs')
const { join } = require('node:path')
const { env, pid } = require('node:process')

let launched = {}

function writeResults(spec, results) {
  if (!results || !results.stats) return
  const id = createHash('sha256').update(spec.relative).digest('hex').slice(0, 16)
  const name = [env.GITHUB_RUN_ATTEMPT || 1, env.SHARD || 0, pid, id].join('-') + '.json'
  mkdirSync('cypress/results', { recursive: true })
  writeFileSync(join('cypress/results', name), JSON.stringify({
    schema: 'mitoshi.cypress/1',
    cypress: launched.cypressVersion,
    browser: launched.browser && launched.browser.name,
    spec: spec.relative,
    started_at: results.stats.startedAt,
    ended_at: results.stats.endedAt,
    tests: (results.tests || []).map((t) => ({
      title: t.title,
      state: t.state,
      duration_ms: t.duration,
      error: t.displayError || '',
      attempts: (t.attempts || []).map((a) => ({ state: a.state })),
    })),
    screenshots: (results.screenshots || []).map((s) => ({ path: s.path })),
    video: results.video || '',
    error: results.error || '',
  }))
}

module.exports = defineConfig({
  retries: { runMode: 2, openMode: 0 },
  video: true,
  e2e: {
    setupNodeEvents(on) {
      on('before:run', (details) => { launched = details || {} })
      on('after:spec', writeResults)
    },
  },
})
```

```yaml
  - run: npx cypress run
  - uses: actions/upload-artifact@v4
    if: ${{ !cancelled() }}
    with:
      name: cypress-${{ matrix.shard }}
      path: |
        cypress/results
        cypress/screenshots
        cypress/videos
```

- **Your own handlers.** Before Cypress 16.3.0 a second `on('after:spec')` or `on('before:run')` replaces the first one. If you already have a handler, call `writeResults(spec, results)` from it instead of adding another.
- The file never holds the Cypress `config` or an environment value. Do not add them: they can contain secrets.
- Several `cypress run` commands on one machine: set `trashAssetsBeforeRuns: false`, or each run deletes the screenshots and videos of the one before.
- A spec file that does not compile has no tests, so it is shown as one failed test named after the file, with the error of the compiler and without a duration.
- What Cypress does not report stays "not available": the error and the duration of each single attempt, the steps, and the worker. The run keeps the state of each attempt, so flaky tests are exact.

## Only JUnit

A JUnit file of either tool works, with less in it. It has no retries, so Mitoshi says that flakiness is **not available** instead of showing zero, and there are no steps or attempts. Name the artifact with `junit` in it. The JUnit file of Cypress holds the full title as one text, so a test read from it is not the same row as the test read from the file above: change format once, not back and forth.

If one run has several formats, each test is counted once and the richest one wins: Playwright blob, Playwright JSON, Cypress results, JUnit. A JUnit file next to a richer report takes nothing away from it. A test that only the JUnit file has is still counted, and Mitoshi says how many tests that is.

## Shards and matrices

Mitoshi joins the reports of every machine of the run.

- **A missing shard.** With `--shard`, every shard number must be reported as often as the others. If a matrix runs three shards in two browsers and one job leaves no report, that shard is marked as missing even though the other browser reported it. A machine that leaves none of its shards cannot be noticed: nothing in the run names it.
- **One test on several machines**, such as the same project on Linux, macOS and Windows, is one row: the worst result counts, and its duration is that of the slowest machine. The same test in two browsers is two rows.
- **The timeline** has one lane per worker of each machine, named after the artifact the report came from. Give each job of the matrix its own artifact name, for example `blob-report-${{ matrix.project }}-${{ matrix.shard }}`. When one artifact holds the reports of several machines, the folder or file inside it is added.

## Which artifacts are read

Artifacts whose name matches [`tests.artifact_globs`](../CONFIG.md#tests): by default a name with `junit`, `test-results`, `playwright`, `blob-report` or `cypress` in it. When a run has artifacts and no name matches, its Tests tab names some of them and gives the lines to add. An artifact uploaded with `archive: false` works too; GitHub gives it the name of its file, so choose one that matches, for example with `PLAYWRIGHT_BLOB_OUTPUT_NAME: blob-report-1.zip`. Mitoshi asks GitHub for byte ranges, so a large artifact is not downloaded in full to read a report inside it; when the storage does not honour ranges, it is downloaded once, up to 1 GiB. Everything left out (too large, expired, another run attempt, an unknown version, a missing shard) is listed with the results.

A completed run is read once in the background and stored, whether or not somebody opens it, so its results stay after the artifact expires. A local `mitoshi serve` reads on demand by default, and there a run is stored when it is opened; `--sync background` stores every run. After a pause or a restart only the newest runs of the last six hours are caught up; an older one gets no alert and no export, and its tests are stored when somebody opens it. Nothing is read while the GitHub budget is low ([what a run costs](../CONFIG.md#a-completed-run)). The media do not: a screenshot, video or trace opens until GitHub deletes the artifact.

A test has pictures only when the test tool saved them, and the lists mark each test that does. Both tools save them for a failure with the configuration above. For the tests that pass too, set `screenshot: 'on'` in Playwright, or call `cy.screenshot()` in Cypress; the artifact grows with every image.

## How to read the results

| Word | Meaning |
| --- | --- |
| Failed | The last attempt did not end as the test expects. A test marked as expected to fail that failed is passed |
| Flaky | It failed and then passed in the same run. The same test in two shards or two browsers is never flaky for that |
| Mixed | It failed and passed in different runs, or run attempts, of one commit. A separate sign from flaky |
| Not run | It was planned and never executed, for example because a hook failed or the run stopped. Not the same as skipped |
| New, known, unknown | The newest earlier result of this test on the default branch passed, failed, or does not exist |
| Broken | At least the last two runs on the default branch failed after one that passed |

A [sink](21-alerting.md#browser-tests-that-broke) can tell your team when a test becomes broken, or when the flaky rate of the default branch goes above a number you choose.

Failures with the same cause are grouped: the first error is compared without its numbers, times, addresses and generated ids.

A ranking of tests or spec files reads the newest 200 runs of each repository in the time range. It stops earlier after 200000 results, which a suite of 2000 tests has in 100 runs, or after 8 MB of different test names; those of a normal suite take less than 1 MB. The page then says that older runs were left out and counts only the runs it read. New, known and unknown compare with the newest 50 runs of the default branch.

A test is identified by its repository, tool, project, file and full title. Renaming a test, or moving it to another file, starts a new history; moving it to another line does not.

## Open an issue

**New issue** on the page of a failed or flaky test opens the form of a new issue on GitHub, and in Jira when the configuration [names a project](../CONFIG.md#issues). The text is already there: the test, the run, the branch and the commit, since when it fails and how often, and the first lines of the error. You read it and send it in your own session. Mitoshi sends nothing and needs no token for it.

- A link has a limit, so a long error is cut, and the text says how many of its lines are there. **Copy the text** has up to 60 lines, for any other tracker and for a form that opens without it.
- Everything that comes from CI stands inside code, so the name of a test cannot mention a person or load an image in your issue.
- Without the `export` permission the text has no error, and the menu says so.
- The address of the test is in the text only when Mitoshi has an address that others can open, so not on `127.0.0.1`.

## A badge for a README

A badge shows how the end-to-end tests of the newest completed run ended, to anybody and without a login. There is none until the configuration [lists the repository](../CONFIG.md#badges). Pick the repository on **End-to-end tests** and press **Badge** over its runs: it gives the lines for the configuration, and once they are there the picture and the Markdown to paste:

```md
[![Browser tests](https://mitoshi.example.com/badge/acme/shop.svg)](https://mitoshi.example.com/#/e2e/acme/shop)
```

| It says | When |
| --- | --- |
| `passed` | No test failed in the end, and every planned test is known to have run or to be skipped on purpose |
| `3 failed` | That many tests failed in their last attempt, over every tool, project and shard of the run |
| `unknown` | Nobody can tell: no run has results yet, the run was interrupted, or a shard or a report is missing. Also when a newer run of the workflow left no results, and that run or the last results have a failure |

- The default branch counts. Add `?branch=release` for another branch and `?workflow=e2e` for one workflow of several: both take only the names the configuration lists, and any other name says `unknown`.
- A pull request never changes it, not even one from a branch with the same name. A workflow that tests pull requests from the default branch, with `workflow_run` or `issue_comment`, does; name another workflow in the address then.
- When only the failed jobs of a run start again, both attempts count together. Starting an old run again changes nothing.
- A result is at most a minute old, and GitHub asks for the picture again on each view of the README. Its image proxy must reach your server, so a badge on `127.0.0.1`, or behind a login of your network, stays broken there.
- What it can and cannot tell a stranger is in [Security](12-security-and-verification.md#the-badge).

## Who can see what

Results need `read_runs`. Error text, steps and media need `export` as well, like job logs, because a screen can show data that GitHub does not mask. Every download of a trace is audited. Media are served only from the artifact of the run that was asked for, images and videos are recognised by their bytes, and anything else, a page included, is a download. Set [`tests.media: off`](../CONFIG.md#tests) to serve none.

Open a downloaded trace with `npx playwright show-trace trace.zip`.

## API and agents

The routes are `GET /api/run/e2e`, `/api/run/e2e/test`, `/api/run/e2e/timeline`, `/api/run/e2e/media`, `/api/e2e`, `/api/e2e/specs`, `/api/e2e/tests` and `/api/e2e/history` ([contract](../CONTRACT.md)). Agents have `list_e2e_runs`, `get_e2e_run`, `get_e2e_test` and `get_e2e_history` ([agents](15-agents.md)).
