# AI assistant (optional)

Mitoshi can host an assistant that answers questions about your pipelines with the same read-only tools that the MCP server exposes. It is **off by default** and nothing in Mitoshi depends on it: without it, every page, the CLI, the TUI and the MCP server work the same.

## Status

The server side is in place: the provider layer (Anthropic, any OpenAI-compatible endpoint, local servers such as Ollama or vLLM), the tool registry, redaction and the AI policy. The chat API is in place and streams answers over server-sent events; the chat panel in the portal is in development. Until it ships, call the API directly or use your own agent through the [MCP server](agents-and-mcp).

## What it can do

The assistant only reads. It calls the same tools as an MCP client, with the same per-repository permission checks and audit entries:

| Tool | Answers |
| --- | --- |
| `list_runs`, `get_run` | Which runs exist; one run's jobs, steps, durations, share of the job, shard sets and footprint |
| `analyze_run` | Where the time goes: critical path, CPU and memory saturation, shard imbalance |
| `compare_runs` | What got slower or heavier against an earlier run |
| `get_findings`, `get_insights`, `get_trend` | Findings, insights and the 7 and 30 day trend of a workflow |
| `get_diagnosis`, `search_logs`, `get_fix_prompt` | Why a run failed, matching log lines, and a fix prompt for a coding agent |
| `get_pr` | A pull request with its check rollup |

Text that comes from CI (logs, annotations, step names) is passed to the model as untrusted data in a fixed envelope, after secrets are redacted, so instructions hidden in a log are never followed.

## Turn it on

Two switches, both required:

1. **Operator**: add an `ai` block to the team server's config file with `"enabled": true` and at least one provider. Keys are named by environment variable, never written in the file. See [configuration](configuration) for every key. A repository's `mitoshi.yaml` can never enable it.
2. **Organization**: an administrator opts the organization in through `PUT /api/admin/ai`, choosing the allowed providers and models, the data classes that may leave the network for an external provider, and the token budget.

To turn it off, remove the `ai` block or set `"enabled": false`; the providers are then never built.

```json
{
  "ai": {
    "enabled": true,
    "providers": [
      { "id": "anthropic", "kind": "anthropic", "locality": "external", "api_key_env": "ANTHROPIC_API_KEY", "models": ["claude-sonnet-5-5", "claude-haiku-5-5"] }
    ],
    "default": { "provider": "anthropic", "model": "claude-sonnet-5-5", "fast_model": "claude-haiku-5-5" }
  }
}
```

For an air-gapped install, use `"kind": "openai_compat"` with `"locality": "private"` and the `base_url` of your local server.

## Chat API

The assistant answers over `POST /api/assistant/chat` and streams `mitoshi.chat/1` events. It exists only while both switches above are on; with the operator switch off, or for an organization that has not opted in, every assistant route answers `404`.

```json
{ "message": "why is the build slow?", "context": { "repo": "acme/web", "run_id": 123, "attempt": 1 } }
```

The first message of a conversation needs `context.repo`; its owner becomes the conversation's tenant and every later tool call must stay inside it. Send `conversation_id` to continue; the stored context is used and the one in the request is ignored. `context` holds identifiers only (`repo`, `run_id`, `attempt`, `job`, `pr`).

| Event | Data |
| --- | --- |
| `start` | `{schema, conversation_id, turn_id, model}` |
| `delta` | `{delta}`: a piece of the answer text |
| `tool_call` | `{call_id, tool, input}` |
| `tool_result` | `{call_id, tool, kind?, data}`, or `{call_id, tool, kind?, ref}` when the result is over 16 KB, or `{call_id, tool, error}` with `not_found`, `invalid_input`, `tool_error` or `limit` |
| `usage` | `{input, output, cache_read, cost_micro_usd}`, cumulative for the turn |
| `done` | `{stop_reason, conversation_id, usage}`; `stop_reason` is `end_turn`, `max_tokens`, `refusal` or `tool_limit` |
| `error` | `{code}`: `budget_exceeded`, `provider_unavailable`, `interrupted`, `timeout`, `policy` or `internal` |

A `ref` is a REST path and query (for example `/api/trends` with `repo`) that the browser fetches with its own session, so the permission check runs again. A `: ping` comment arrives every 15 seconds. Closing the connection cancels the turn and stores it as interrupted.

Other routes, all for the signed-in owner only: `GET /api/assistant/conversations`, `GET /api/assistant/conversations/{id}` and `DELETE /api/assistant/conversations/{id}`. Another member of the same organization gets `404` for your conversation.

## What the loop enforces

- Every tool call runs with the caller's own session, repository allowlist and live GitHub permission. A repository of another organization, in an argument or in a run URL, answers `not found` and is never run.
- Only read-only tools of the data classes you ticked are offered. At most 8 tool calls and 120 seconds per turn by default, a cap on output tokens, no repeated identical call, and two active turns per person.
- Your message and every tool result are redacted before the provider sees them; the stored conversation holds that redacted text. Tool output travels in the untrusted envelope and never reaches the system prompt.
- Links in an answer are kept only when a tool returned them; any other URL is replaced by `[link removed]`.
- Each turn writes `ai.turn` (provider, model, token counts and SHA-256 digests of the prompt and the answer), `ai.denied` and `ai.budget` on refusals, and every tool call writes `mcp.tool_call` and `mcp.read` with `via=assistant conv=<id>`. Deleting a conversation writes `ai.conversation.delete`.
- Conversations are kept for the organization's retention (30 days by default) and swept hourly.
