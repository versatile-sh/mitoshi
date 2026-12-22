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

## A run with several attempts

After "Re-run failed jobs", GitHub shows the jobs that did not run again as part of the new attempt, and the Tests tab of that attempt shows their results too: it holds the whole suite, not only the shards that ran again. A line above the results tells how many tests are from an earlier attempt and which shards have no newer report, and each of these tests and spec files names its attempt. When the job of a shard ran again and left no report, the old report does not take its place, and the page says so. "Re-run all jobs" deletes the artifacts of the earlier attempts, so their pages keep only what Mitoshi has stored.

When vtc runs a shard again with `--earlier`, it runs only the specs that failed and keeps the results of the others. The page of that attempt shows the whole shard, and says of each kept result which attempt it is from. The start and the duration of the run are those of what ran again, and the timeline draws the work of an earlier attempt on lanes of its own, from the start of that attempt.

Lists, rates, rankings and histories count each result once, under the attempt that ran it. The list of runs shows a new attempt with the tests it ran, and says how many results are from before.

## Which artifacts are read

Artifacts whose name matches [`tests.artifact_globs`](../CONFIG.md#tests): by default a name with `junit`, `test-results`, `playwright`, `blob-report` or `cypress` in it. When a run has artifacts and no name matches, its Tests tab names some of them and gives the lines to add. An artifact uploaded with `archive: false` works too; GitHub gives it the name of its file, so choose one that matches, for example with `PLAYWRIGHT_BLOB_OUTPUT_NAME: blob-report-1.zip`. Mitoshi asks GitHub for byte ranges, so a large artifact is not downloaded in full to read a report inside it; when the storage does not honour ranges, it is downloaded once, up to 1 GiB. Everything left out (too large, expired, made by another run attempt, an unknown version, a missing shard) is listed with the results.

A completed run is read once in the background and stored, so its results stay after the artifact expires. The media do not: a screenshot, video or trace opens until GitHub deletes the artifact.

A test has pictures only when the test tool saved them, and the lists mark each test that does. Both tools save them for a failure with the configuration above. For the tests that pass too, set `screenshot: 'on'` in Playwright, or call `cy.screenshot()` in Cypress; the artifact grows with every image.

## How to read the results

| Word | Meaning |
| --- | --- |
| Failed | The last attempt did not end as the test expects. A test marked as expected to fail that failed is passed |
| Flaky | It failed and then passed in the same run. The same test in two shards or two browsers is never flaky for that |
| Mixed | It failed and passed in different runs, or run attempts, of one commit. A separate sign from flaky |
| Not run | It was planned and never executed, for example because a hook failed or the run stopped. Not the same as skipped. A spec file that a shard never started, because vtc stopped after `max-failures`, is listed as not run with that reason; its tests are not known, so they are in no total |
| New, known, unknown | The newest result of this test in an earlier run of the default branch passed, failed, or does not exist |
| Broken | At least the last two runs on the default branch failed after one that passed |

A browser test can fail while its job passes, for example with `continue-on-error`. The Failures tab of such a run says that no job failed and lists the browser tests that did, with a link to their causes.

Failures with the same cause are grouped. The text that is compared is the first line of the error and what it was about: the locator, the expected value, the name of the image, or what the test was waiting for. It is compared without what changes from run to run: long numbers, times, addresses, generated ids, the value received and how many pixels differ. The error that only says that the test ran out of time gives way to the one after it, which says at what.

Two limits to know. An assertion that names nothing, such as `expect(received).toBe(expected)`, is grouped by the file it is in, so two of them in one file with the same expected value are one group; a message of your own (`expect(total, 'cart total').toBe(3)`) sets them apart. And a short random word inside a locator or a message looks like a name, so each value makes a group of its own.

A ranking of tests or spec files reads the newest 200 runs of each repository in the time range. It stops earlier after 200000 results, which a suite of 2000 tests has in 100 runs, or after 8 MB of different test names; those of a normal suite take less than 1 MB. The page then says that older runs were left out and counts only the runs it read. New, known and unknown compare with the newest 50 runs of the default branch.

The list of runs, the figures above the lists and the errors read more: the newest 5000 run attempts of each repository. The errors stop earlier after 8 MB of different error texts and test names. Of one run Mitoshi keeps 1 MB of names for its errors; a test past that is listed by its id and still opens.

A test is identified by its repository, tool, project, file and full title. Renaming a test, or moving it to another file, starts a new history; moving it to another line does not.

## Over time

**End-to-end tests** in the sidebar shows every followed repository, or the one you pick, over the time range of the page.

- **Tests in a run** says if the suite grows: the tests and the spec files of the middle run of each day, with the change since the first day of the range. Two tools of one run count together. A run that misses a shard, or whose report lists failures only, does not count, so a lost shard never looks like deleted tests. With several repositories on the page the middle run mixes their suites; pick one to read its growth.
- **Errors** says which error costs the most: how many attempts failed with it, retries included, in how many tests and runs, how much time those attempts took, and when it was first and last seen. A row opens the tests that had it, and each test opens in the newest run where it did. The errors of two repositories are never added up. The grouping, and what it cannot tell apart, is the one [above](#how-to-read-the-results).
- **CSV** saves the list on the screen with every row of the time range, not only the ones shown (a list shows at most 300): runs, spec files, tests, flaky and slowest tests, errors, the tests with one error, the history of a test and, in a run, its tests. A fact that is not available is an empty cell. A cell that starts with `=`, `+`, `-`, `@`, a tab or a line break gets an apostrophe, so a spreadsheet does not run it as a formula. The text of an error is in the file only for a person who has `export`.

## How many machines

Over the Timeline of a finished run stands what another number of machines would change, for example: *7 machines instead of 4, files divided by time: 3m 40s, 3m 09s less, 3 more machine minutes.* The button beside it compares every number from one to twice the present one: how long the run would take, and the time of all machines together, which is the part that costs money.

- **How it is counted.** The files are divided by the times they had in this run: the longest first, each to the machine with the least work. Tests that ran at the same time can be on different machines, tests that waited for each other cannot. A machine also costs what the machines of this run spent outside their tests: checkout, installation, upload.
- **Files divided by time.** The `--shard` option of Playwright divides by the number of tests or files, not by their time, so a run can also gain without another machine: the sentence then says that the present number is enough and how much time the division would save. To get these times, whatever divides the suite must know how long each file takes.
- **The best number** is the smallest one whose time is within 10% of the shortest. More machines cost their start-up time and win little.
- **What sets the limit.** When one file is longer than the share of a machine, more machines do not help, and the sentence names the file. Divide it, or let its tests run in parallel. The limit can also be one test, tests that wait for each other, or a job that runs beside the shards.
- **How far to trust it.** The last line of the comparison gives the same arithmetic for the run as it was, next to the time it really took. Past 10% of difference there is no forecast.
- **When it is not available.** The report has no start times (Cypress without its result file, JUnit), a shard left no report or stopped early, the attempt kept results of an earlier one, the machines ran different lists of tests, or the job of a machine was not found in the run. The page says which.

## Who can see what

Results need `read_runs`. Error text, steps and media need `export` as well, like job logs, because a screen can show data that GitHub does not mask. Every download of a trace is audited. Media are served only from the artifact of the run that was asked for, images and videos are recognised by their bytes, and anything else, a page included, is a download. Set [`tests.media: off`](../CONFIG.md#tests) to serve none.

Open a downloaded trace with `npx playwright show-trace trace.zip`.

## API and agents

The routes are `GET /api/run/e2e`, `/api/run/e2e/test`, `/api/run/e2e/timeline`, `/api/run/e2e/media`, `/api/e2e`, `/api/e2e/specs`, `/api/e2e/tests`, `/api/e2e/errors`, `/api/e2e/errors/tests` and `/api/e2e/history` ([contract](../CONTRACT.md)); the lists take `format=csv`. Agents have `list_e2e_runs`, `get_e2e_run`, `get_e2e_test`, `get_e2e_history`, `list_e2e_errors` and `get_e2e_machines` ([agents](15-agents.md)).
