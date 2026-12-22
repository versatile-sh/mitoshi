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

Cypress itself writes no file that keeps the retries of a test. Without vtc, add this to the configuration: it writes one small JSON file per spec from the documented `after:spec` event, with no package to install, and the progress file that lets you [follow the suite while it runs](#while-the-suite-runs).

```js
// cypress.config.js
const { defineConfig } = require('cypress')
const { createHash } = require('node:crypto')
const { appendFileSync, mkdirSync, writeFileSync } = require('node:fs')
const { join } = require('node:path')
const { env, pid } = require('node:process')

let launched = {}

function writeProgress(line) {
  appendFileSync('cypress-progress.ndjson', JSON.stringify({ ...line, at: new Date() }) + '\n')
}

function outcomeOf({ state, attempts }) {
  const states = (attempts || []).map((a) => a.state)
  if (states.includes('failed') && states.includes('passed')) return 'flaky'
  return { pending: 'skipped', skipped: 'not_run' }[state] || state
}

function writeResults(spec, results) {
  if (!results || !results.stats) return
  const { startedAt, endedAt, failures } = results.stats
  const tests = results.tests || []
  const id = createHash('sha256').update(spec.relative).digest('hex').slice(0, 16)
  const name = [env.GITHUB_RUN_ATTEMPT || 1, env.SHARD || 0, pid, id].join('-') + '.json'
  mkdirSync('cypress/results', { recursive: true })
  writeFileSync(join('cypress/results', name), JSON.stringify({
    schema: 'mitoshi.cypress/1',
    cypress: launched.cypressVersion,
    browser: launched.browser && launched.browser.name,
    spec: spec.relative,
    started_at: startedAt,
    ended_at: endedAt,
    tests: tests.map((t) => ({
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
  writeProgress({
    type: 'spec',
    spec: spec.relative,
    status: failures || results.error ? 'failed' : 'passed',
    duration_ms: new Date(endedAt) - new Date(startedAt),
    tests: tests.map((t) => ({
      title: t.title,
      status: outcomeOf(t),
      duration_ms: t.duration,
      retries: Math.max((t.attempts || []).length - 1, 0),
    })),
  })
}

module.exports = defineConfig({
  retries: { runMode: 2, openMode: 0 },
  video: true,
  e2e: {
    setupNodeEvents(on) {
      on('before:run', (details) => {
        launched = details || {}
        writeProgress({
          schema: 'mitoshi.spec.progress/1',
          type: 'start',
          runner: 'cypress',
          shard: Number(env.SHARD) || undefined,
          shards: Number(env.SHARDS) || undefined,
          specs: launched.specs && launched.specs.length,
        })
      })
      on('before:spec', (spec) => {
        writeProgress({ type: 'spec', spec: spec.relative, status: 'running' })
      })
      on('after:spec', writeResults)
      on('after:run', (results) => {
        writeProgress({ type: 'end', status: results && results.totalFailed === 0 ? 'passed' : 'failed' })
      })
    },
  },
})
```

```yaml
  - run: npx cypress run
    env:
      SHARD: ${{ matrix.shard }}
      SHARDS: 3
  - uses: actions/upload-artifact@v4
    if: ${{ !cancelled() }}
    with:
      name: cypress-${{ matrix.shard }}
      path: |
        cypress/results
        cypress/screenshots
        cypress/videos
```

- **Your own handlers.** Before Cypress 16.3.0 a second handler of the same event, such as `on('after:spec')`, replaces the first one. If you already have one, call `writeResults(spec, results)` or `writeProgress` from it instead of adding another.
- **Your own split.** `SHARD` and `SHARDS` say which part of the specs this machine runs and how many parts there are; Cypress does not split them itself. They only serve the [live view](#while-the-suite-runs), which then also names the machines it did not hear from. Leave them out when every machine runs all the specs.
- The files never hold the Cypress `config` or an environment value. Do not add them: they can contain secrets.
- Several `cypress run` commands on one machine: set `trashAssetsBeforeRuns: false`, or each run deletes the screenshots and videos of the one before.
- A spec file that does not compile has no tests, so it is shown as one failed test named after the file, with the error of the compiler and without a duration.
- What Cypress does not report stays "not available": the error and the duration of each single attempt, the steps, and the worker. The run keeps the state of each attempt, so flaky tests are exact.

## Only JUnit

A JUnit file of either tool works, with less in it. It has no retries, so Mitoshi says that flakiness is **not available** instead of showing zero, and there are no steps or attempts. Name the artifact with `junit` in it. The JUnit file of Cypress holds the full title as one text, so a test read from it is not the same row as the test read from the file above: change format once, not back and forth.

If one run has several formats, each test is counted once and the richest one wins: Playwright blob, Playwright JSON, Cypress results, JUnit. A JUnit file next to a richer report takes nothing away from it. A test that only the JUnit file has is still counted, and Mitoshi says how many tests that is.

## While the suite runs

The report of a machine arrives when its job uploads it, at the end. To see each spec as it ends, and a failed test when its spec does, let the [sampler](04-sampler-action.md) follow the suite: start it at the top of the job with a relay and the progress file of the suite.

```yaml
permissions:
  contents: read
  actions: read
  id-token: write
steps:
  - uses: actions/checkout@v4
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      relay: otlp
      endpoint: https://mitoshi.example.com
      progress-file: playwright-progress.ndjson
      setup-go: "true"
  - run: npx playwright test --shard=${{ matrix.shard }}/3
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    if: always()
    with:
      command: stop
      artifact-suffix: e2e-${{ matrix.shard }}
```

| Who runs the suite | `progress-file` |
| --- | --- |
| Playwright, with the reporter below | `playwright-progress.ndjson` |
| Cypress, with the configuration above | `cypress-progress.ndjson` |
| [vtc](26-vtc.md) (`vtc spec test --shard <i>`), with nothing to add | `.vtc/spec/<i>/progress.ndjson`, so `.vtc/spec/${{ matrix.shard }}/progress.ndjson` in a matrix; vtc counts `<i>` from 0 |

The path starts at the root of the checkout, so a suite that runs in `web` writes `web/playwright-progress.ndjson`. The file may appear later than the sampler. Keep the upload of the report: only the report has the error, the steps and the screenshots of a test.

For Playwright, save this reporter next to the configuration and add it to the list, `[['blob'], ['line'], ['./mitoshi-progress.mjs']]`. It uses the documented reporter events only and installs no package.

```js
// mitoshi-progress.mjs
import { appendFileSync } from 'node:fs'

const outcomes = { expected: 'passed', unexpected: 'failed', flaky: 'flaky', skipped: 'skipped' }

const write = (line) =>
  appendFileSync('playwright-progress.ndjson', JSON.stringify({ ...line, at: new Date() }) + '\n')

const fileOf = (test) => test.titlePath()[2]

const resultOf = (test) => {
  const [, project, , ...title] = test.titlePath()
  const asExpected = test.results.some((r) => r.status === test.expectedStatus)
  return {
    title,
    project,
    status: test.outcome() === 'skipped' && !asExpected ? 'not_run' : outcomes[test.outcome()],
    duration_ms: test.results.reduce((sum, r) => sum + r.duration, 0),
    retries: Math.max(test.results.length - 1, 0),
  }
}

export default class MitoshiProgress {
  specs = new Map()

  printsToStdio() {
    return false
  }

  onBegin(config, suite) {
    for (const test of suite.allTests()) {
      const spec = this.specs.get(fileOf(test)) ?? { tests: [], left: new Set() }
      spec.tests.push(test)
      spec.left.add(test)
      this.specs.set(fileOf(test), spec)
    }
    write({
      schema: 'mitoshi.spec.progress/1',
      type: 'start',
      runner: 'playwright',
      shard: config.shard?.current,
      shards: config.shard?.total,
      specs: this.specs.size,
    })
  }

  onTestBegin(test) {
    const spec = this.specs.get(fileOf(test))
    if (spec.began) return
    spec.began = Date.now()
    write({ type: 'spec', spec: fileOf(test), status: 'running' })
  }

  onTestEnd(test, result) {
    const runsAgain = result.status !== test.expectedStatus && result.retry < test.retries
    const { left } = this.specs.get(fileOf(test))
    if (!runsAgain) left.delete(test)
    if (left.size === 0) this.ended(fileOf(test))
  }

  onEnd(result) {
    for (const [file, { left }] of this.specs) if (left.size > 0) this.ended(file)
    write({ type: 'end', status: result.status === 'passed' ? 'passed' : 'failed' })
  }

  ended(file) {
    const { tests, began } = this.specs.get(file)
    const results = tests.map(resultOf)
    const some = (status) => results.some((t) => t.status === status)
    write({
      type: 'spec',
      spec: file,
      status: some('failed') ? 'failed' : some('not_run') ? 'not_run' : 'passed',
      duration_ms: began && Date.now() - began,
      tests: results,
    })
  }
}
```

What the Tests tab of the run then shows:

- **Each machine**: the specs that ended of those it was given, the spec it runs now and since when. A machine that stopped sending says when it was last heard, and a shard nobody heard from yet has its row too.
- **Each spec that ended**, the newest first, with its failed and flaky tests under it. A test opens when the report of its machine is here.
- **Totals so far.** They are never final. The report of a machine takes the place of what came live, so a test counts once, and when the run ends the tab shows the usual report. A run that ended without a report keeps what came live, and says so. A local `mitoshi serve` reads GitHub only when you ask: live results still come by themselves there, but the reports and the end of the run wait for a refresh or for the auto-refresh interval you pick.
- **Long suites.** The list shows the newest 100 rows, a button adds more, up to 500. The report has every result.
- **No spec at work.** Some runners get all their specs in one process and tell the results together at the end. The machine then says how many specs it has and that they may come all at once.
- **A rerun of failed jobs** starts its own live results, with only the machines that run again. A spec that vtc carried over from an earlier attempt counts as done, without a time.

Live results have names, outcomes and times, never the text of an error. They need `read_samples`, like the other live tests of a job, and they are not stored: the report has them. With `relay: checkrun` they come about every 30 seconds and the runner needs no server to reach. Another runner can write the file too: the [contract](../CONTRACT.md#progress-file-of-a-browser-suite) has its lines.

## Shards and matrices

Mitoshi joins the reports of every machine of the run.

- **A missing shard.** With `--shard`, every shard number must be reported as often as the others. If a matrix runs three shards in two browsers and one job leaves no report, that shard is marked as missing even though the other browser reported it. A machine that leaves none of its shards cannot be noticed: nothing in the run names it.
- **One test on several machines**, such as the same project on Linux, macOS and Windows, is one row: the worst result counts, and its duration is that of the slowest machine. The same test in two browsers is two rows.
- **The timeline** has one lane per worker of each machine, named after the artifact the report came from. Give each job of the matrix its own artifact name, for example `blob-report-${{ matrix.project }}-${{ matrix.shard }}`. When one artifact holds the reports of several machines, the folder or file inside it is added.

## Which artifacts are read

Artifacts whose name matches [`tests.artifact_globs`](../CONFIG.md#tests): by default a name with `junit`, `test-results`, `playwright`, `blob-report` or `cypress` in it. When a run has artifacts and no name matches, its Tests tab names some of them and gives the lines to add. An artifact uploaded with `archive: false` works too; GitHub gives it the name of its file, so choose one that matches, for example with `PLAYWRIGHT_BLOB_OUTPUT_NAME: blob-report-1.zip`. Mitoshi asks GitHub for byte ranges, so a large artifact is not downloaded in full to read a report inside it; when the storage does not honour ranges, it is downloaded once, up to 1 GiB. Everything left out (too large, expired, another run attempt, an unknown version, a missing shard) is listed with the results.

A completed run is read once in the background and stored, so its results stay after the artifact expires. The media do not: a screenshot, video or trace opens until GitHub deletes the artifact.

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

Failures with the same cause are grouped: the first error is compared without its numbers, times, addresses and generated ids.

A ranking of tests or spec files reads the newest 200 runs of each repository in the time range. It stops earlier after 200000 results, which a suite of 2000 tests has in 100 runs, or after 8 MB of different test names; those of a normal suite take less than 1 MB. The page then says that older runs were left out and counts only the runs it read. New, known and unknown compare with the newest 50 runs of the default branch.

A test is identified by its repository, tool, project, file and full title. Renaming a test, or moving it to another file, starts a new history; moving it to another line does not.

## Who can see what

Results need `read_runs`. Error text, steps and media need `export` as well, like job logs, because a screen can show data that GitHub does not mask. Every download of a trace is audited. Media are served only from the artifact of the run that was asked for, images and videos are recognised by their bytes, and anything else, a page included, is a download. Set [`tests.media: off`](../CONFIG.md#tests) to serve none.

Open a downloaded trace with `npx playwright show-trace trace.zip`.

## API and agents

The routes are `GET /api/run/e2e`, `/api/run/e2e/test`, `/api/run/e2e/timeline`, `/api/run/e2e/media`, `/api/e2e`, `/api/e2e/specs`, `/api/e2e/tests` and `/api/e2e/history` ([contract](../CONTRACT.md)). Agents have `list_e2e_runs`, `get_e2e_run`, `get_e2e_test` and `get_e2e_history` ([agents](15-agents.md)).
