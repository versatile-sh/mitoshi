# AI assistant (optional)

Mitoshi can host an assistant that answers questions about your pipelines with the same read-only tools that the MCP server exposes. It is **off by default** and nothing in Mitoshi depends on it: without it, every page, the CLI, the TUI and the MCP server work the same.

## Status

The server side is in place: the provider layer (Anthropic, any OpenAI-compatible endpoint, local servers such as Ollama or vLLM), the tool registry, redaction and the AI policy. The chat API and the chat panel in the portal are in development; until they ship, use your own agent through the [MCP server](agents-and-mcp).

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
