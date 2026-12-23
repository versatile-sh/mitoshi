# vtc

[vtc](https://github.com/versatile-sh/vtc) writes one versioned run record per run or CI shard: `.vtc/runs/<id>/run.json`, schema `vtc.run/1` (the older `shinsoku.run/1` is read too). It holds what a dashboard needs and never a command or an environment value: per test the outcome, time, whether the test cache replayed it, retries and flaky label; per run CPU, peak memory, cache hits and misses, the time the cache saved, and vtc's own hints. Mitoshi reads those records with no change to vtc.

## Send the records

Wrap the job that runs vtc with the [sampler action](04-sampler-action.md). These are the two lines that matter; nothing else is needed:

```yaml
steps:
  - uses: actions/checkout@v4
  - uses: versatile-sh/mitoshi/action@<commit-sha>
  - run: vtc test --shard ${{ matrix.shard }} --plan plan.json
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    if: always()
    with:
      command: stop
      artifact-suffix: shard-${{ matrix.shard }}
```

At `stop` the sampler copies the run records written during the job (`.vtc/runs/*/run.json` under the workspace, newer than the job start, at most 16 records and 32 MiB, regular files only) into its artifact `mitoshi-samples-<suffix>` under `vtc/<run id>/run.json`. Set `vtc-records: "false"` on the `stop` step to leave them out. The artifact keeps its 7 days.

The server reads the artifact once per run, like a JUnit report, and keeps what it found in its cache. A record with another schema is skipped with a debug log line; a record over 8 MiB, a malformed one or an unsafe archive path is skipped too. Numbers are clamped and text is clipped, so a hostile record cannot grow a report.

## What Mitoshi shows

| Where | What comes from the records |
|---|---|
| **Tests** (Insights) | The tests of the records join the JUnit ones, counted once when both name the same test. A `vtc` badge marks a test read from a record. Cached tests are left out of the usual time and of the slowest 5%. The flaky list gains a **Retries** column. The panel notes read `vtc cache 82% hit, 1m 12s saved` |
| **Flaky** | A test vtc labelled `flaky` (it failed and then passed on a rerun) is an exact flake signal for its run; the commit heuristics stay as the fallback |
| **Findings** | vtc's hints become `VTC001` findings: one per kind and subject in a run, at most 10, with the impact vtc estimated as the saving. See the [detector catalog](09-detectors-and-diagnosis.md) |
| `GET /api/tests` | `vtc` totals (records, cache hit rate, time saved, CPU, peak memory) and the shard sets with their balance (slowest shard over the mean of the shards of one run) |
| MCP `get_test_profile` | The same for an agent, for one repository and optionally one test or package |

## Follow a browser suite

`vtc spec test --shard <i>` writes a line to `.vtc/spec/<i>/progress.ndjson` when a spec starts and when it ends. Name that file in the sampler and the Tests tab of the run shows each spec as it ends, with no reporter to add:

```yaml
- uses: versatile-sh/mitoshi/action@<commit-sha>
  with:
    relay: otlp
    endpoint: https://mitoshi.example.com
    progress-file: .vtc/spec/${{ matrix.shard }}/progress.ndjson
```

[Browser tests](27-end-to-end-tests.md#while-the-suite-runs) has the whole workflow and what the tab shows. The results of the shard come from its record folder, uploaded as an artifact.

## Give the timings back to vtc

vtc balances shards from a timing file (`--times`, default `.vtc/times.json`). Mitoshi can build one from the records of the last 20 completed runs of a branch: the usual time of each package and test, in the same format vtc writes, so vtc reads it unchanged.

A workflow needs no stored secret: the job asks GitHub for its own OIDC token, with the audience of your server (`mitoshi` by default, the `oidc.audience` of the server), and sends it as the bearer.

```yaml
permissions:
  contents: read
  id-token: write

steps:
  - uses: actions/checkout@v4
  - name: Fetch the vtc timings
    run: |
      mkdir -p .vtc
      token="$(curl -fsS -H "Authorization: Bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" \
        "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=mitoshi" | jq -r .value)"
      curl -fsS -H "Authorization: Bearer $token" \
        "$MITOSHI/api/tests/timings?repo=$GITHUB_REPOSITORY&branch=main" > .vtc/times.json
  - run: vtc plan unit --shards 4
```

- `repo` is required and must be one the caller may read: the same checks as the runs list (`read_runs`, and the caller's own GitHub read access). A repository the caller cannot read answers `404`.
- `branch` limits the runs to one branch; leave it out for every branch. `step` keeps the records of one vtc task and names it in the file; vtc ignores a file that names another step.
- A test the vtc cache replayed carries no time and is not exported. A unit that failed in some runs is timed from the runs where it passed.
- The answer is `application/json` with `Cache-Control: no-store`, and the header `X-Timing-Records` counts the records used. With no records it is an empty valid file, so the step never breaks a pipeline.
- **Job OIDC token.** The same verifier, issuer and audience as the sampler ingest. The token opens only the repository in its `repository` claim: `repo` must equal it (any case) and be on the server's allowlist, else `404`; a bad, expired or wrong-audience token is `401`. It is read-only, opens nothing else, is rate limited per repository (`429`) and each use is audited as `timings.oidc` with the run id. It works on a server that has sign-in and the Actions OIDC verifier (the one the sampler ingest uses) turned on.
- **A signed-in person.** The session cookie, or `Authorization: Bearer` with the session that `mitoshi login --server` saves (`~/.config/mitoshi/keyring/<server>.json`, up to 12 hours), keeps working with the checks of the runs list.
