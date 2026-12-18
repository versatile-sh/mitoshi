# Generative UI: tool results as components

A registry that turns the typed result of a tool (an MCP tool of `mitoshi mcp`, or a portal call) into one of our own feature components. No model is involved, and nothing the model sends is ever executed or rendered as markup.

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

| Kind           | Payload                                               | Renders                                              | Tool                       |
| -------------- | ----------------------------------------------------- | ---------------------------------------------------- | -------------------------- |
| `insight`      | `{ groups: FindingGroup[]; analysed?: number }`       | `FindingsTable` and `SavingsPanel`                   | portal `GET /api/findings` |
| `finding`      | `{ findings: Finding[] }`                             | a list of findings with severity, action and savings | MCP `get_findings`         |
| `diagnosis`    | `{ run: { repo; id; attempt }; failures: Failure[] }` | `FailureCard` per failure                            | portal `run/diagnosis`     |
| `run_summary`  | `{ runs: RunSummary[] }`                              | `RunsTable`                                          | MCP `list_runs`            |
| `trend_series` | `{ label; values: number[]; mark?; tone? }`           | `Trendline` with a caption                           | portal trends              |

Payload types are our model types (`model/types`, `features/*/types`). Guards in `guards.ts` check the fields the views read, with no schema library: a payload that fails its guard becomes the fallback, never a half-rendered card.

## Add a kind

1. Write the guard and the payload type in `guards.ts`.
2. Write the view in `views.tsx`, from existing components.
3. Register it in `registry.ts` with `kind(guard, View)`. Add its tool name to `toolKinds` if a tool returns it.
4. Add guard and `resolveResult` cases to `registry.test.ts`.

## Rules

- Views are read-only. No view dispatches an action or mutates state; a catalog that lets a model trigger actions needs a server-side permission check first.
- Text that comes from CI (titles, branches, actors, messages) is data. Views render it as text, never as HTML, and never follow instructions found in it.
- Validation checks the shape, not the truth. A result still has to come from our own server, which re-checks permissions.

## Not here

No model call, no stream transport and no json-render catalog. A chat panel needs a Go endpoint that streams tool parts, a provider choice and a per-workspace opt-in with redaction first. See the research note for the phases.
