export const ACTION_REF = 'versatile-sh/mitoshi/action@main'

export const SERVE_COMMAND = 'mitoshi serve --repo owner/name --open'

export const KEEP_HISTORY_COMMAND = 'mitoshi serve --repo owner/name --store file:$HOME/.local/share/mitoshi'

export const LOGIN_COMMAND = 'gh auth login'

export const TOKEN_COMMAND = 'export GH_TOKEN=<your token>'

export const LOCAL_RUN_COMMAND = 'mitoshi run --step "build=go build ./..."'

export const MCP_COMMAND = 'claude mcp add mitoshi -- mitoshi mcp'

export const MCP_JSON = `{ "mcpServers": { "mitoshi": { "command": "mitoshi", "args": ["mcp"] } } }`

export const SAMPLER_STEPS = `- uses: ${ACTION_REF}
  with:
    setup-go: "true"
- run: go test ./...
- uses: ${ACTION_REF}
  if: always()
  with:
    command: stop`
