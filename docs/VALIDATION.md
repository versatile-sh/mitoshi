# End-to-end validation

The acceptance matrix of Mitoshi, with light workloads only. Rows marked **Dispatch** need one run of
[e2e-synthetic.yml](../.github/workflows/e2e-synthetic.yml) (`workflow_dispatch` only, about 3 minutes, small jobs);
every other row runs from a laptop or a scratch server and needs only a read token (`GITHUB_TOKEN` or `gh auth login`).
No heavy action is ever used: the synthetic workflow sleeps, burns CPU for 25 s and holds memory for 20 s.

Build once: `go build -o /tmp/mitoshi ./cmd/mitoshi`, then use `/tmp/mitoshi` below.

## The synthetic workflow

| Job | What it does | Detector it must trigger |
| --- | --- | --- |
| `shards (1..4)` | `Run shard N` sleeps 20 / 25 / 30 / 70 s | `PAR001` on group `shards` (slowest about 1.9x the mean) |
| `burn` step `CPU burn` | one `yes` per core for 25 s | `RES002` on that step only |
| `burn` step `Memory alloc` | touches memory up to 92% used for 20 s | `RES003` on that step only |
| `burn` step `Idle` | `sleep 15` | nothing |
| `oidc-self-test` | requests an OIDC token for audience `mitoshi` and validates it with `e2e/oidccheck` | job green |
| `go-test-fail`, `lint-fail`, `tsc-fail`, `missing-tool`, `oom-kill`, `flaky`, `failfast` | fail on purpose (input `failures`, default on) | the failure classifiers and diagnosis |
| `darwin` | `sleep 10` on `macos-latest` with the sampler | samples collected on darwin |

Inputs: `slow=true` adds 20 s to shard 1; `relay=checkrun` makes the sampler publish live check runs.

The memory step aims at 92% used because `RES003` fires from 90% in two consecutive samples; 70% would never trigger
it. The allocation is capped at 85% of total RAM and at `MemAvailable` minus 8% of total, and it exits after 20 s.

## Acceptance matrix

`<run>` is the run of the dispatch, `<slow-run>` the one dispatched with `slow=true`.

| # | Behaviour | Needs | Command | Expected observable result |
| --- | --- | --- | --- | --- |
| 1 | Golden numbers on a real public run | read token | `/tmp/mitoshi analyze https://github.com/versatile-sh/vtc/actions/runs/50322554217 --format json` | `PAR001` for `portability (windows-latest)` ratio 2.70 (4 jobs, slowest 822 s, mean about 305 s) and for `portability (macos-15-intel)` ratio 2.16 (3 jobs); `REL003` on the macOS shard (1829 s of a 30 min timeout); no `PAR001` on `test-shard` (1.14) nor `race` (1.20) |
| 2 | Same, as Markdown | read token | `/tmp/mitoshi analyze <url> --format md` | The same findings as a table, ratios to two decimals |
| 3 | Runs list live | read token | `/tmp/mitoshi serve --repo versatile-sh/vtc --addr 127.0.0.1:7788 --open=false`, then `curl -s '127.0.0.1:7788/api/runs?repo=versatile-sh/vtc'` and open `http://127.0.0.1:7788/` | JSON list of recent runs; the dashboard shows the same list; press refresh to update a running run (or start with `--sync=background` and it updates within the `--fast` interval, 3 s) |
| 4 | Step % live against final timings | **Dispatch** | While the run is in progress open `http://127.0.0.1:7788/run/versatile-sh/mitoshi/<id>/1` (serve started with `--repo versatile-sh/mitoshi`); afterwards `/tmp/mitoshi analyze <run-url> --format json` | Live: `Run shard 4` grows to the largest share and the shares of a job sum to about 100%. Final: step durations match the GitHub UI to the second and the final percentages equal those computed from them |
| 5 | Detectors fire exactly where expected | **Dispatch** | `/tmp/mitoshi analyze <run-url> --format json` | `PAR001` on group `shards`; `RES002` targets `burn` / `CPU burn` only; `RES003` targets `burn` / `Memory alloc` only; no `RES002` or `RES003` on `Idle`, on any shard job, on `oidc-self-test` or on `darwin` |
| 6 | Regression delta | **Dispatch** twice | Dispatch once with `slow=false` (`<run>`), once with `slow=true` (`<slow-run>`), then `/tmp/mitoshi analyze <slow-run-url> --format md` and the `compare_runs` MCP tool on both | Shard 1 is about 20 s slower (`Run shard 1` 20 s to 40 s), reported as worse than history; the other shards and the `burn` steps are within noise; the `PAR001` ratio drops (about 1.9x to 1.6x) because the mean rises |
| 7 | CPU history kept in the local file store | **Dispatch** + read token | `/tmp/mitoshi serve --repo versatile-sh/mitoshi --store file:/tmp/mitoshi-store --open=false`, wait for the run to finish, stop, start again with the same `--store`, then `ls /tmp/mitoshi-store/versatile-sh/mitoshi /tmp/mitoshi-store/versatile-sh/mitoshi/samples` | `runs.jsonl` and `samples/github-<id>-<attempt>.ndjson` exist under `<store>/<owner>/<repo>/`; after the restart `GET /api/trends?repo=versatile-sh/mitoshi` still returns the run and `GET /api/run/samples` returns its CPU samples |
| 8 | Enterprise webhook with HMAC | scratch server | See "Row 8" | `202 accepted`, `202 accepted`, `401`, `202 duplicate`, one line for each delivery |
| 9 | OIDC self-test | **Dispatch** | Job `oidc-self-test` | Log lines `claim iss: pass`, `claim aud: pass`, `claim exp: pass`, `claim repository: pass`, `claim run_id: pass`, `signature RS256: pass`; the token never appears in the log |
| 10 | Darwin collection | **Dispatch** | `/tmp/mitoshi analyze <run-url> --format json` and open the `darwin` job | The job has samples (CPU, memory, disk) and no "no samples" finding |
| 11 | MCP smoke | none | See "Row 11" | `initialize` answers with protocol and `serverInfo`; `tools/list` returns `list_runs`, `get_run`, `analyze_run`, `get_diagnosis`, `get_fix_prompt`, `get_findings`, `compare_runs` |
| 12 | TUI smoke | read token | `/tmp/mitoshi tui --repo versatile-sh/vtc` | The runs list renders in the terminal and `q` quits; with `NO_COLOR=1` there is no color |
| 13 | Relay to check runs | **Dispatch** with `relay=checkrun` | Open the run's checks tab while it runs | A check run per job updates live with the footprint; with `relay=none` none is created |
| 14 | Unit evidence for the helpers | CI | `go test ./e2e/...` in the normal CI job | `oidccheck` rejects wrong audience, issuer, expiry, repository, run id, unknown key and bad signature; `webhook-replay` gets 202, 202, 401, 202-duplicate from a fake server |

### Row 8: webhook replay

Run a scratch team server on a throwaway config (never a production secret):

```sh
export MITOSHI_WEBHOOK_SECRET="$(openssl rand -hex 24)"
export MITOSHI_SESSION_KEY="$(openssl rand -hex 32)"
export MITOSHI_CLIENT_SECRET="scratch"
cat > /tmp/mitoshi-server.json <<'JSON'
{
  "listen": "127.0.0.1:8080",
  "public_url": "http://127.0.0.1:8080",
  "store": "file:/tmp/mitoshi-server-store",
  "repos": ["versatile-sh/vtc"],
  "session_key_env": "MITOSHI_SESSION_KEY",
  "github": {"client_id": "scratch", "client_secret_env": "MITOSHI_CLIENT_SECRET", "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET"}
}
JSON
/tmp/mitoshi server --config /tmp/mitoshi-server.json &
go run ./e2e/webhook-replay --url http://127.0.0.1:8080/api/webhook
```

Expected output, one line per delivery, exit 0:

```text
workflow_run valid           HTTP 202 accepted  ok
workflow_job valid           HTTP 202 accepted  ok
workflow_run bad signature   HTTP 401           ok
workflow_run duplicate       HTTP 202 duplicate ok
```

Any `MISMATCH` exits 1. The payloads under `e2e/webhook-replay/testdata` follow the documented GitHub examples and name
`versatile-sh/vtc`, which the allowlist above accepts. The counters `accepted`, `bad_signature` and `duplicate` are in
`mitoshi_webhook_deliveries_total` of `/metrics`, which a team server refuses without a token: use an
[API token](AUTH.md#api-tokens) with the scope `metrics`.

### Row 11: MCP smoke

```sh
/tmp/mitoshi mcp <<'RPC'
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
RPC
```

Expected: two JSON lines (the notification gets no reply), the first with `result.serverInfo`, the second with seven tools.

## What this does not prove

- Sampler accuracy against an external profiler: the burn steps prove detection, not exact percentages.
- Windows runners: no Windows job is dispatched, to keep the workload light.
- GitHub Enterprise Server: use `--api-url` against a real instance; the replay only proves the HMAC and dedupe path.
