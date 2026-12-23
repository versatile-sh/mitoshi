# Test results

Mitoshi reads the results of your tests from the artifacts your workflow already uploads, for every stack. The unit and integration tests of Go, pytest, Jest, Vitest, Java, .NET, Rust and [the others](#every-other-stack) come from the report their tool writes. Playwright and Cypress also bring the retries, the steps, screenshots, videos and traces of each test. A run says what broke and if that is new, a pull request says what the change did to the tests, and each test has its history across runs. Nothing is recorded by a third party and no key is needed. The bytes stay in GitHub artifacts; Mitoshi opens them when a person asks for one.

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
const { appendFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } = require('node:fs')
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

function fileOf(ending, ...parts) {
  const id = createHash('sha256').update(parts.join('\0')).digest('hex').slice(0, 16)
  mkdirSync('cypress/results', { recursive: true })
  return join('cypress/results', [env.GITHUB_RUN_ATTEMPT || 1, env.SHARD || 0, pid, id].join('-') + ending)
}

function replayOf(spec, title, retry) {
  return fileOf('.replay.ndjson', spec, ...title, retry)
}

function keepReplay({ spec, title, retry, from, text, last }) {
  const source = last && existsSync(spec) && { type: 'source', file: spec, text: readFileSync(spec, 'utf8') }
  writeFileSync(replayOf(spec, title, retry), source ? text + JSON.stringify(source) + '\n' : text, { flag: from ? 'a' : 'w' })
  return null
}

function attemptOf(spec, title, { state }, retry) {
  const replay = replayOf(spec, title, retry)
  return existsSync(replay) ? { state, replay } : { state }
}

function writeResults(spec, results) {
  if (!results || !results.stats) return
  const { startedAt, endedAt, failures } = results.stats
  const tests = results.tests || []
  writeFileSync(fileOf('.json', spec.relative), JSON.stringify({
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
      attempts: (t.attempts || []).map((a, retry) => attemptOf(spec.relative, t.title, a, retry)),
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
      on('task', { 'mitoshi:replay': keepReplay })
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

### Compare screenshots in Cypress

Cypress compares screenshots only with a plugin, and each plugin writes its pictures into a folder of its own. Upload that folder with the results: the test that failed then shows them side by side, one over the other behind a slider, or as the difference.

| Plugin | Versions | Folder to upload |
| --- | --- | --- |
| `@simonsmith/cypress-image-snapshot` | 9 to 11 | `cypress/snapshots` |
| `cypress-image-snapshot` | 3, 4 | `cypress/snapshots` |
| `cypress-visual-regression` | 5, 6 | `cypress/snapshots` |
| `cypress-image-diff-js` | 2 | `cypress-image-diff-screenshots` |
| `cypress-image-diff-js` | 1 | `cypress-visual-screenshots` |
| `@frsource/cypress-plugin-visual-regression-diff` | 3, 4 | `cypress/e2e/**/__image_snapshots__` |
| `@pixsame/cypress-plugin-visual-regression-diff` | 1 | `cypress/e2e/**/__image_snapshots__` |

```yaml
      path: |
        cypress/results
        cypress/screenshots
        cypress/videos
        cypress/snapshots
```

- **Upload the whole folder**, with the baselines that are already in your repository. Mitoshi reads the artifacts of the run and nothing else; without the baseline it shows the other pictures and says which one is missing. When a visual test failed and none of its pictures came, its page names the folder to add.
- **How a picture finds its test.** The plugins write no report, so Mitoshi goes by the folder of the spec file and by the name of the picture: the title of the test, or the name you give to the command when the error of the test has it. When two tests of a file could have made the same picture, it does not choose. Both show it and say that the report does not tell which one it is from.
- **One file with three pictures.** The two `image-snapshot` plugins put the baseline, the difference and the new picture into one file. Mitoshi cuts it, also with `diffDirection: 'vertical'`. With `onlyDiff: true` the file holds the difference alone; the new picture is then missing, and the page says so.
- **Several attempts.** `cypress-visual-regression` keeps the pictures of each attempt. The others write them again each time, so they stand with the last attempt that failed.
- **Folders and names of your own.** The folders above are the defaults. Another place works too as long as the last folders keep their names, such as `base`, `actual` and `diff`; a template that changes the names of the files does not.

These plugins are made and maintained by other people. Mitoshi reads the files they write and ships nothing of them.

### Record the steps of a Cypress test

A screenshot shows how a test ended. A recording lets you [step through it](#replay-a-test): the page before and after each command, the console, the network and the source. The configuration above already keeps what the tests send; two things are left.

1. Save the recorder of your Mitoshi, `https://mitoshi.example.com/replay/mitoshi-replay.js`, as `cypress/support/mitoshi-replay.js`. It is one readable file that needs no package.
2. Start it in the support file:

```js
// cypress/support/e2e.js
import './mitoshi-replay.js'

globalThis.MitoshiReplay.cypress({ mask: ['[data-private]'] })
```

- **What is recorded.** Each failed attempt, and every attempt of a test that was tried again. `keep: 'all'` records the tests that passed too. Nothing is written under `cypress open`, unless you set `interactive: true`.
- **Where it goes.** One file per attempt next to the results, at most 8 MB; `limits: { total: 4_000_000 }` makes it smaller. When an attempt has more, its steps and the page of the failure stay, other late pages are left out, and the replay says so.
- **What is never written.** Passwords, one-time codes and card fields, the values of parameters such as `token` or `secret` in an address, headers, cookies, storage, and the bodies of requests. Name the rest in `mask`, a list of selectors: text and values inside them become dots before anything leaves the page. A command with `{ log: false }` is not recorded, and what it types is hidden.
- **What a recording lacks.** Pages of another origin (`cy.origin`), the console and the network of an inner frame, WebSocket messages, and the styles of a sheet from another origin unless its `<link>` has `crossorigin`.
- The recorder uses only documented events of Cypress, asks the network for nothing and does not change the result of a test.

## Every other stack

The unit and integration tests of any stack have the same pages. Write a report with what the tool already has, upload it, and give the artifact a name with `test-results` or `junit` in it:

| Stack | Command | What the report tells |
| --- | --- | --- |
| Go | `go test -json ./... > test.json` | Packages with their times, subtests, reruns of gotestsum, builds that failed |
| pytest | `pytest --junitxml=junit.xml` | Files, classes and parameters, the message of the assertion |
| Jest | `jest --json --outputFile=test-results.json` | Files, titles in levels, files that could not be loaded |
| Vitest | `vitest run --reporter=json --outputFile=test-results.json` | The same as Jest |
| Node.js | `node --test --test-reporter=junit --test-reporter-destination=junit.xml` | Titles in levels, the place of the failure |
| Java, Kotlin, Scala | Gradle and Maven write `TEST-*.xml` on their own | Classes, reruns of Surefire |
| .NET | `dotnet test --logger trx` | Classes, categories as tags, start and end of each test |
| Rust | `cargo nextest run --profile ci` with a JUnit report, or libtest JSON lines | Crates and binaries, reruns of nextest |
| RSpec | `rspec --format RspecJunitFormatter --out junit.xml` | Files and full descriptions |
| WebdriverIO | its `junit` reporter | Specs, with the browser as the project |
| PHPUnit, Swift, ExUnit, GoogleTest | their JUnit file | Classes, modules or suites |
| Bats, prove, Deno and others | TAP | Tests and groups |

```yaml
  - run: go test -json ./... > test.json
  - uses: actions/upload-artifact@v4
    if: ${{ !cancelled() }}
    with:
      name: test-results-${{ matrix.os }}
      path: test.json
```

- **A shard of [vtc](26-vtc.md)** of any of these stacks is read from its record folder: upload `.vtc/spec/<i>` or `.vtc/shards/<i>` whole. The record in it names the shard, so one that left nothing is reported as missing. Its default artifact names, such as `test-shard-0`, need a pattern of their own in [`tests.artifact_globs`](../CONFIG.md#tests): `"*shard*"`.
- **The same tests in two formats** count once, and the report that tells more wins. Upload both when you need both.
- **What a format cannot tell** is said to be not available, never zero. A plain JUnit file has no attempts, so it cannot tell a flaky test from one that passed; run the failed tests again with the tool (`--rerun-fails` of gotestsum, `rerunFailingTestsCount` of Surefire, `retries` of nextest) and the report has both tries.
- **The page uses the words of the tool**: packages for Go, classes for Java and .NET, files for pytest and Jest, specs only where the tool has specs.
- **A run with several stacks** opens on all of them together, with the stack of each test beside it. The switch above the figures shows one alone.
- **A run of tens of thousands of tests** opens with the 5,000 that tell most, failures first. The figures count all, the filters of the Tests view search all, and the CSV has every one.

## Only JUnit

A JUnit file of Playwright or Cypress works, with less in it. It has no retries, so Mitoshi says that flakiness is **not available** instead of showing zero, and there are no steps or attempts. Name the artifact with `junit` in it. The JUnit file of Cypress holds the full title as one text, so a test read from it is not the same row as the test read from the file above: change format once, not back and forth.

If one run has several formats of a browser suite, each test is counted once and the richest one wins: Playwright blob, Playwright JSON, Cypress results, JUnit. A JUnit file next to a richer report takes nothing away from it. A test that only the JUnit file has is still counted, and Mitoshi says how many tests that is.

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
- **A rerun of failed jobs** starts its own live results. A machine that does not run again keeps its row, with the results and the number of the attempt they are from. A spec that vtc carried over from an earlier attempt counts as done, without a time.

Live results have names, outcomes and times, never the text of an error. They need `read_samples`, like the other live tests of a job, and they are not stored: the report has them. With `relay: checkrun` they come about every 30 seconds and the runner needs no server to reach. Another runner can write the file too: the [contract](../CONTRACT.md#progress-file-of-a-browser-suite) has its lines.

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

A completed run is read once in the background and stored, whether or not somebody opens it, so its results stay after the artifact expires. A local `mitoshi serve` reads on demand by default, and there a run is stored when it is opened; `--sync background` stores every run. After a pause or a restart only the newest runs of the last six hours are caught up; an older one gets no alert and no export, and its tests are stored when somebody opens it. Nothing is read while the GitHub budget is low ([what a run costs](../CONFIG.md#a-completed-run)). The media do not: a screenshot, video or trace opens until GitHub deletes the artifact.

A test has pictures only when the test tool saved them, and the lists mark each test that does. Both tools save them for a failure with the configuration above. The pictures that a visual check compares come with the blob report of Playwright; Cypress needs [the folder of its plugin](#compare-screenshots-in-cypress). For the tests that pass too, set `screenshot: 'on'` in Playwright, or call `cy.screenshot()` in Cypress; the artifact grows with every image.

## How to read the results

| Word | Meaning |
| --- | --- |
| Failed | The last attempt did not end as the test expects. A test marked as expected to fail that failed is passed |
| Flaky | It failed and then passed in the same run. The same test in two shards or two browsers is never flaky for that |
| Mixed | It failed and passed in different runs, or run attempts, of one commit. A separate sign from flaky |
| Not run | It was planned and never executed, for example because a hook failed or the run stopped. Not the same as skipped. A spec file that a shard never started, because vtc stopped after `max-failures`, is listed as not run with that reason; its tests are not known, so they are in no total |
| New, Known, Not on main | The newest earlier result of this test on the base branch, here `main`, passed, failed, or does not exist. While that branch has no results at all, a failure has none of the three |
| Broken | At least the last two runs on the base branch failed after one that passed |
| Quarantined | It failed, and somebody took it out of the verdict: the failure is shown and counted, and turns nothing red. **Quarantine ended** marks one whose last day is over, so its failure counts again |

A test can fail while its job passes, for example with `continue-on-error`. The Failures tab of such a run says that no job failed and lists the tests that did, with a link to their causes.

A [destination](21-alerting.md#tests-that-broke) of alerts can tell your team when a test becomes broken, or when the flaky rate of the default branch goes above a number you choose.

Failures with the same cause are grouped. The text that is compared is the first line of the error and what it was about: the locator, the expected value, the name of the image, or what the test was waiting for. It is compared without what changes from run to run: long numbers, times, addresses, generated ids, the value received and how many pixels differ. The error that only says that the test ran out of time gives way to the one after it, which says at what.

Two limits to know. An assertion that names nothing, such as `expect(received).toBe(expected)`, is grouped by the file it is in, so two of them in one file with the same expected value are one group; a message of your own (`expect(total, 'cart total').toBe(3)`) sets them apart. And a short random word inside a locator or a message looks like a name, so each value makes a group of its own.

A ranking of tests or spec files reads the newest 200 runs of each repository in the time range. It stops earlier after 200000 results, which a suite of 2000 tests has in 100 runs, or after 8 MB of different test names; those of a normal suite take less than 1 MB. The page then says that older runs were left out and counts only the runs it read. New, known and unknown compare with the newest 50 runs of the base branch: the one the pull request goes into, or the default branch for a run of no pull request.

The list of runs, the figures above the lists and the errors read more: the newest 5000 run attempts of each repository. The errors stop earlier after 8 MB of different error texts and test names. Of one run Mitoshi keeps 1 MB of names for its errors; a test past that is listed by its id and still opens.

A test is identified by its repository, tool, project, file and full title. Renaming a test, or moving it to another file, starts a new history; moving it to another line does not.

## Replay a test

**Replay** on the page of a test opens the recording of an attempt: the page of the application as it was at each step, with the console, the network and the source of the same moment. The button is there when the attempt left a recording. A list of attempts stands above it when the test ran more than once.

It opens at the step that failed.

- **Page** shows the page after the step, or before it, with a mark on what the step acted on. A page wider than the panel is made smaller to fit; **Actual size** shows it pixel for pixel.
- **The time line** under it has the pictures of the screen, a bar for each step and a mark for each error and failed request. Press or drag it to go to a moment. Play goes on by itself and cuts long waits short.
- **Steps, Error, Console, Network and Source** follow the moment; a message or a request that came later is muted. Choose a row to go there; a message or a request then opens in full.
- **Compare with** puts a second attempt beside the first, step by step. **Differences** lists what one of them did, printed or received and the other did not.
- **The address** keeps the step, the list and the second attempt, so a link shows a colleague the same moment. Back returns to the test.

| Key | Does |
| --- | --- |
| `←` `→` | The step before or after that acts on the page or checks it |
| `↑` `↓` | In a list, the row above or below |
| `Home` `End` | The first or the last step |
| `Space` | Play or pause |
| `b` | The page before the step, or after it |

### Where a recording comes from

| Suite | What to keep |
| --- | --- |
| Playwright 1.49 to 1.66 | The trace: `trace: 'on-first-retry'` or `'retain-on-failure'`, in the blob report or attached to a JUnit file. Its options `snapshots`, `screenshots` and `sources` give the pages, the pictures and the source; all three are on unless your configuration turns them off |
| Cypress | The [recorder](#record-the-steps-of-a-cypress-test) in the support file |
| Any other browser suite | The [same script](../REPLAY.md#record-any-other-suite), started by the suite itself |

- **Another version of Playwright** may write a trace this server cannot read. The page then says which version it is and offers the download, which `npx playwright show-trace trace.zip` opens.
- **What the recording does not have** is said in its place, with the option that adds it.
- **Size.** A file of up to 32 MB is fetched from GitHub once and kept in the private cache of the server for a while. A larger one is read in place, only the parts a step needs, when the artifact was uploaded with `compression-level: 0`; the traces are compressed already, so that costs little space. In a compressed artifact it has to be fetched whole, once.
- **How long.** A recording opens until GitHub deletes the artifact.

The pages come from a test, so they are shown as pictures that can be read and selected: no script runs in them, they load nothing from any address, and a click in them does nothing ([how](../SECURITY-MODEL.md#pages-of-a-replay)).

## Over time

**Tests** in the sidebar, on its **Results** view, shows how the suites of every followed repository, or of the one you pick, did over the time range of the page, whatever they are written in.

- **Overview** says how many tests fail and how many are flaky, how many runs were clean and how long one takes. Under these figures stand the tests that need a look, the errors that come most, and one chart over time: the runs or the tests by result, the duration of a run, the share of failing and of flaky runs, or the size of the suite, one point a day, or an hour for a range of up to two days. A click on a column opens the runs behind it. Each figure and each list has the way to all of its rows.
- **Suites** has one row for what one stack runs in one repository: how many of its runs failed, how many were flaky, its time and its size. A row opens the overview of that suite.
- **Runs**, **Files** (packages or classes, when the chosen stack has those), **Tests** and **Errors** are the lists. **Tests** has three lists: all of them, the ones that failed in the most runs first, the flaky ones and the slowest. A row says in how many of its runs the test failed or was flaky. A flaky test is flaky **often** when it had one of its two signs in 20% of the runs it ran in or more, **sometimes** from 5%, else **rarely**.
- **A test or an error opens beside its list**: a test with its past results, an error with its whole text and the tests that had it. The list keeps its place, the address has what is open, and in a narrow window it lies over the list.
- **Filters** hold for every section: stack, branch, project, tag, system and author. One is there once the runs of the time range have two values of it. They stand in the address, so a link opens the same view. A run that was stored before the filters existed has no author, system or tag.

- **Tests in a run** says if the suite grows: the tests of the middle run of each day, with the change since the first day of the range. Several stacks of one run count together. A run that misses a shard, or whose report lists failures only, does not count, so a lost shard never looks like deleted tests. With several repositories on the page the middle run mixes their suites; pick one to read its growth.
- **Errors** says which error costs the most: how many attempts failed with it, retries included, in how many tests and runs, how much time those attempts took, and when it was first and last seen. Each test of an error opens in the newest run where it had it. The errors of two repositories are never added up. The grouping, and what it cannot tell apart, is the one [above](#how-to-read-the-results).
- **Save as CSV**, in the menu at the end of the row of the tabs, saves the list on the screen with every row of the time range, not only the ones shown (a list shows at most 300): suites, runs, files, tests, flaky and slowest tests, errors, the tests with one error, the history of a test and, in a run, its tests. A fact that is not available is an empty cell. A cell that starts with `=`, `+`, `-`, `@`, a tab or a line break gets an apostrophe, so a spreadsheet does not run it as a formula. The text of an error is in the file only for a person who has `export`.

## How many machines

Over the Timeline of a finished run stands what another number of machines would change, for example: *7 machines instead of 4, files divided by time: 3m 40s, 3m 09s less, 3 more machine minutes.* The button beside it compares every number from one to twice the present one: how long the run would take, and the time of all machines together, which is the part that costs money.

- **How it is counted.** The files are divided by the times they had in this run: the longest first, each to the machine with the least work. Tests that ran at the same time can be on different machines, tests that waited for each other cannot. A machine also costs what the machines of this run spent outside their tests: checkout, installation, upload.
- **Files divided by time.** The `--shard` option of Playwright divides by the number of tests or files, not by their time, so a run can also gain without another machine: the sentence then says that the present number is enough and how much time the division would save. To get these times, whatever divides the suite must know how long each file takes.
- **The best number** is the smallest one whose time is within 10% of the shortest. More machines cost their start-up time and win little.
- **What sets the limit.** When one file is longer than the share of a machine, more machines do not help, and the sentence names the file. Divide it, or let its tests run in parallel. The limit can also be one test, tests that wait for each other, or a job that runs beside the shards.
- **A machine with nothing to run** counts among the present ones, and the sentence says so first. It is common when the suite is divided by time and has few files.
- **How far to trust it.** The last line of the comparison gives the same arithmetic for the run as it was, next to the time it really took. Past 10% of difference there is no forecast.
- **When it is not available.** The report has no start times (Cypress without its result file, JUnit), a shard left no report or stopped early, the attempt kept results of an earlier one, the machines ran different lists of tests, or the job of a machine was not found in the run. The page says which.

## Open an issue

**New issue** on the page of a failed or flaky test opens the form of a new issue on GitHub, and in Jira when the configuration [names a project](../CONFIG.md#issues). The text is already there: the test, the run, the branch and the commit, since when it fails and how often, and the first lines of the error. You read it and send it in your own session. Mitoshi sends nothing and needs no token for it.

- A link has a limit, so a long error is cut, and the text says how many of its lines are there. **Copy the text** has up to 60 lines, for any other tracker and for a form that opens without it.
- Everything that comes from CI stands inside code, so the name of a test cannot mention a person or load an image in your issue.
- Without the `export` permission the text has no error, and the menu says so.
- The address of the test is in the text only when Mitoshi has an address that others can open, so not on `127.0.0.1`.

## Set a test aside

**Quarantine** on the page of a failed or flaky test, and on the history of a test, takes its failures out of every verdict for 7, 30 or 90 days, or without an end. It asks for a reason and keeps who did it. The failure stays on the page with its mark, and once the day comes it counts again by itself. In a team only an admin can do it. [What a quarantine changes](14-concepts.md#flaky-tests-and-quarantine).

## A badge for a README

A badge shows how the tests of the newest completed run ended, to anybody and without a login. There is none until the configuration [lists the repository](../CONFIG.md#badges). Pick the repository on the **Results** view of **Tests**, open the menu at the end of the row of the tabs and choose **Badge for a README**: it gives the lines for the configuration, and once they are there the picture and the Markdown to paste:

```md
[![Test results](https://mitoshi.example.com/badge/acme/shop.svg)](https://mitoshi.example.com/tests?var-repo=acme/shop)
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

A [replay](#replay-a-test) needs the same permissions as the trace it comes from, and opening one is audited like a download. A downloaded trace opens with `npx playwright show-trace trace.zip`.

## What a change did

**Compare** in the Tests tab of a run, and **Tests** on the page of a pull request, say what a change did to each suite. A run is compared with its base: the newest run before it of the same workflow that has test reports, on the branch the pull request goes into. A run of no pull request is compared with the default branch.

| List | The tests |
| --- | --- |
| New failures | failed here, and passed in their newest earlier result on the base branch |
| Failures with nothing to compare with | failed here and have no result on the base branch |
| Known failures | failed here and on the base branch |
| Fixed | failed in the base and passed here. A test that is gone, skipped or flaky here is not fixed |
| Newly flaky, Flaky before too, No longer flaky | needed a retry only here, in both runs, or only in the base |
| Added, Removed | are only here, or only in the base. A renamed test is one of each |
| In changed spec files | are in a spec file that the pull request changes |

- **Run the suite on the base branch too**, on each push or once a day. A suite that runs only for pull requests has no base, and then nobody can tell a new failure from a known one.
- **What is not known is not a zero.** When a shard or an artifact is missing, or the run is still going, a list says "at least 3", and the removed tests are left out because they may only be late or lost. The page names what is missing.
- A JUnit file does not tell retries, so flaky tests cannot be compared with one.

Scripts read the same from `GET /api/run/e2e/compare` and `GET /api/pr/e2e` ([contract](../CONTRACT.md#a-test-suite-and-its-base)), and agents from the tool `get_e2e_comparison` ([the way to a repair](17-agent-task-guides.md#repair-the-browser-tests-that-a-change-broke)).

## In the pull request

[`mitoshi analyze`](10-cli-tui-mcp.md#analyze) brings the comparison to GitHub: `--comment` keeps one comment on the pull request up to date, and `--status` sets a commit status that a branch rule can require. It needs no server. Add one last job to the workflow that runs the suite:

```yaml
  test-report:
    if: ${{ always() }}
    needs: [unit, e2e]
    runs-on: ubuntu-latest
    permissions:
      actions: read
      contents: read
      pull-requests: write
      statuses: write
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.27'
      - run: go install github.com/versatile-sh/mitoshi/cmd/mitoshi@<commit-sha>
      - run: mitoshi analyze "$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID" --format md --comment --status
        env:
          GH_TOKEN: ${{ github.token }}
```

- **`needs` names every other job of the workflow**, also those without tests. The run counts as complete when only this job is open. With another one open, the status stays pending and the comment says that the run is still going.
- **`if: ${{ always() }}`** starts the job after a failed or cancelled one too, which is when it matters.
- **Permissions.** `actions: read` is for the runs and their artifacts, `contents: read` for the checkout, which brings your `mitoshi.yaml`, `pull-requests: write` for the comment and `statuses: write` for the status. Leave out the ones you do not use; without the comment, `pull-requests: read` is enough to find the base branch.
- **The comment** has the figures of both runs, the new failures with the first line of each error, and the known, fixed and flaky tests, folded. After it come the findings of the run. Names and errors stand inside code, so a test cannot mention a person or load an image there.
- Add `--summary` to have the same text in the summary of the run.
- **Two workflows with tests** need two names for their statuses, such as `--status-name 'mitoshi / nightly'`. Each workflow keeps a comment of its own on the pull request.
- **Tests in quarantine.** With a [list of them](10-cli-tui-mcp.md#tests), `--quarantine quarantine.json` shows their failures apart and keeps them out of the status. The file can come from your server in a step before, or stand in the repository.

### A status that a branch rule can require

Add `mitoshi / tests` to the required checks of the branch. Require the status, not the job: the job is green when it could send the status, also a red one.

| Status | When |
| --- | --- |
| Green | Every report is there, and no more tests failed than you allow |
| Red, with the numbers | More tests failed, or were flaky, than you allow. Without limits that is any failed test |
| Red, with the reason | A report, a shard or an artifact is missing, or tests did not run. Missing results are never green |
| Pending | Another job of the run is still going |

The limits are [`tests.limits`](../CONFIG.md#tests) in `mitoshi.yaml`. This one lets the failures pass that the base branch already has, and no new one:

```yaml
tests:
  limits: { new_failed: 0 }
```

- A failure with nothing to compare with counts as new.
- In the run of a pull request the limits come from the files of that pull request, so it can change them. The second workflow below takes them from the default branch.
- A job that dies before it uploads its report leaves a missing shard, or a project or tool that only the base has. A suite that is split by hand, or has no base yet, can lose a job without a trace, so require its jobs too.

### Pull requests from forks

GitHub gives the run of a fork a token that can only read, so the last job cannot send the comment or the status, and fails. Use a workflow of its own in place of the last job. It starts when the other one is over, and works for every pull request:

```yaml
name: browser test report
on:
  workflow_run:
    workflows: [ci]
    types: [completed]
permissions: {}
jobs:
  report:
    runs-on: ubuntu-latest
    permissions:
      actions: read
      contents: read
      pull-requests: write
      statuses: write
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.27'
      - run: go install github.com/versatile-sh/mitoshi/cmd/mitoshi@<commit-sha>
      - run: mitoshi analyze "$RUN_URL" --format md --comment --status
        env:
          RUN_URL: ${{ github.event.workflow_run.html_url }}
          GH_TOKEN: ${{ github.token }}
```

`workflows` holds the `name` of the workflow that runs the suite. GitHub takes this file, and the checkout, from the default branch, so a pull request can change neither the job nor the limits. Never check out or run the code of the pull request here: this job has a token that can write.

## API and agents

The routes are `GET /api/run/e2e`, `/api/run/e2e/tests`, `/api/run/e2e/causes`, `/api/run/e2e/test`, `/api/run/e2e/timeline`, `/api/run/e2e/media`, `/api/run/e2e/replay`, `/api/e2e`, `/api/e2e/suites`, `/api/e2e/specs`, `/api/e2e/tests`, `/api/e2e/errors`, `/api/e2e/errors/tests` and `/api/e2e/history` ([contract](../CONTRACT.md)); the lists take `format=csv`. Agents have `list_e2e_runs`, `get_e2e_run`, `get_e2e_test`, `get_e2e_history`, `list_e2e_errors`, `get_e2e_machines` and `get_e2e_replay` ([agents](15-agents.md)).
