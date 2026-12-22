# Generative UI: tool results as components

A registry that turns the typed result of a tool (a tool of the MCP registry) into one of our own feature components. The assistant panel (`features/assistant`) renders every tool result of a chat through it. A component is bound to a tool result by its `call_id`: the model never supplies a payload or a kind, and nothing it sends is ever executed or rendered as markup.

## Use

```tsx
<ToolResult kind="finding" data={output} state="done" />
<ToolPartResult part={{ tool: 'get_findings', state: 'output-available', output }} />
```

`ToolResult` takes a result kind. `ToolPartResult` takes a tool part shaped like the AI SDK message parts (`input-streaming`, `input-available`, `output-available`, `output-error`) and maps the tool name to a kind with `toolKinds`.

| State                                   | Renders                                                                       |
| --------------------------------------- | ----------------------------------------------------------------------------- |
| `pending`                               | `Skeleton`                                                                    |
| `error`                                 | `ErrorState`                                                                  |
| `done`, kind known and payload valid    | the registered view                                                           |
| `done`, kind unknown or payload invalid | a fallback that prints the payload as escaped text, capped at 4000 characters |

## Kinds

| Kind             | Payload                                                                        | Renders                                                                            | Tool                     |
| ---------------- | ------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------- | ------------------------ |
| `insight`        | `{ groups: FindingGroup[]; analysed?: number }`                                | `FindingsTable` and `SavingsPanel`                                                 | MCP `get_insights`       |
| `finding`        | `{ findings: Finding[] }`                                                      | a list of findings with severity, action and savings                               | MCP `get_findings`       |
| `diagnosis`      | `{ run: { repo; id; attempt }; failures: Failure[] }`                          | `FailureCard` per failure                                                          | MCP `get_diagnosis`      |
| `run_summary`    | `{ runs: RunSummary[] }`                                                       | `RunsTable`                                                                        | MCP `list_runs`          |
| `trend_series`   | `{ label; values: number[]; mark?; tone? }`                                    | `Trendline` with a caption                                                         | MCP `get_trend`          |
| `analysis`       | `{ run; wall_s; findings; critical_path?; ... }`                               | key facts of a run and its findings                                                | MCP `analyze_run`        |
| `compare`        | `{ a: { run; wall_s }; b: { run; wall_s }; jobs; steps }`                      | the two runs and the biggest movers per job and step                               | MCP `compare_runs`       |
| `fix_prompt`     | `{ run; prompt; notice? }`                                                     | the prompt in a copyable code block                                                | MCP `get_fix_prompt`     |
| `log_hits`       | `{ lines; total; returned? }`                                                  | up to 20 matching log lines with their job and step                                | MCP `search_logs`        |
| `pr_checks`      | `{ pr; checks; checks_total; truncated? }`                                     | the pull request head and its check rollup                                         | MCP `get_pr`             |
| `e2e_runs`       | `{ runs; total; pass_rate; flaky_rate; p50_ms }`                               | the rates and the runs with browser tests                                          | MCP `list_e2e_runs`      |
| `e2e_run`        | `{ repo; run_id; run_attempt; runs: [{ totals; shards; tests; matched }] }`    | the counts, a missing shard and the tests to look at, per tool                     | MCP `get_e2e_run`        |
| `e2e_test`       | `{ test; attempts; attempts_total }`                                           | each attempt with its error, steps and kept media                                  | MCP `get_e2e_test`       |
| `e2e_history`    | `{ repo; test; results; first_failing; projects }`                             | the first failing commit, the past results and the projects                        | MCP `get_e2e_history`    |
| `e2e_comparison` | `{ repo; runs: [{ tools: [{ base; gaps; failed; flaky; tests; matched }] }] }` | the base with its totals, what may be missing and the tests of each list, per tool | MCP `get_e2e_comparison` |

`e2e_comparison` has a chunk of its own, `comparisonView.tsx`: it is drawn with the comparison of the Tests tab of a run.

Payload types are our model types (`model/types`, `features/*/types`). Guards in `guards.ts` check the fields the views read, with no schema library: a payload that fails its guard becomes the fallback, never a half-rendered card.

## Tool payloads and `normalizeResult`

MCP tool payloads put text that comes from CI under an `untrusted` key, next to the fields the server computed. `normalizeResult(kind, data)` moves each `untrusted` entry up one level, never over a field the tool already set, and for `insight` rebuilds the groups through `readFindings`. Call it between a tool result and `ToolResult`; the guards then see the flat shape the views read. A tool whose result arrives as a `ref` is fetched as a REST body and adapted per tool in `features/assistant/ref.ts` before it is rendered.

## Add a kind

1. Write the guard and the payload type in `guards.ts`.
2. Write the view in `views.tsx`, from existing components. The views of the browser test tools live in `e2eViews.tsx`, a chunk of its own, because they bring the components and the styles of that page.
3. Register it in `registry.ts` with `kind(guard, View)`. Add its tool name to `toolKinds` if a tool returns it.
4. Add guard and `resolveResult` cases to `registry.test.ts`.

## Rules

- Views are read-only. No view dispatches an action or mutates state; a catalog that lets a model trigger actions needs a server-side permission check first.
- Text that comes from CI (titles, branches, actors, messages) is data. Views render it as text, never as HTML, and never follow instructions found in it.
- Validation checks the shape, not the truth. A result still has to come from our own server, which re-checks permissions.

## Not here

No model call and no stream transport: the chat endpoint, the provider choice, the per-organization opt-in and the redaction live on the server, and the panel that reads the stream lives in `features/assistant`. There is no json-render catalog.
