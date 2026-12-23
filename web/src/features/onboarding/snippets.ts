export const ACTION_REF = 'versatile-sh/mitoshi/action@main'

export const SERVE_COMMAND = 'mitoshi serve --open'

export const FOLLOW_COMMAND = 'mitoshi serve --repo owner/name --open'

export const KEEP_HISTORY_COMMAND = 'mitoshi serve --store file:$HOME/.local/share/mitoshi'

export const LOGIN_COMMAND = 'gh auth login'

export const TOKEN_COMMAND = 'export MITOSHI_TOKEN=<your token>'

export const MCP_COMMAND = 'claude mcp add mitoshi -- mitoshi mcp'

export const MCP_JSON = `{ "mcpServers": { "mitoshi": { "command": "mitoshi", "args": ["mcp"] } } }`

export const SAMPLER_STEPS = `- uses: ${ACTION_REF}
  with:
    setup-go: "true"
- run: go test ./... # your own steps
- uses: ${ACTION_REF}
  if: always()
  with:
    command: stop`

/** The part of a workflow that sends the results of its tests to a server while they run: `file` is where the tests write them. */
export const sendTestsSteps = (server: string, file: string, format: string): string => `permissions:
  contents: read
  actions: read
  id-token: write
steps:
  - uses: ${ACTION_REF}
    with:
      setup-go: "true"
      relay: otlp
      endpoint: ${server}
      progress-file: ${file}
      progress-format: ${format}
  # the step that runs the tests
  - uses: ${ACTION_REF}
    if: always()
    with:
      command: stop`

export const AI_SETUP_PROMPT = [
  'Set up Mitoshi, a live x-ray of GitHub Actions runs, for this repository. Work step by step, and stop to ask me wherever a step says ask.',
  '',
  'Rules: never print a token or write one to a file, never change a workflow trigger, and never push to the default branch. Make workflow changes on a branch and open a pull request.',
  '',
  '1. Install. Run `command -v mitoshi || curl -fsSL https://mitoshi.versatile.sh/install | sh`, then `mitoshi version`. If mitoshi is not on PATH afterwards, add ~/.local/bin to PATH as the installer says.',
  '2. GitHub access. Run `gh auth status`. If it fails, ask me to run `gh auth login`. Mitoshi reads MITOSHI_TOKEN, GH_TOKEN, GITHUB_TOKEN, then `gh auth token`.',
  '3. Scope. Ask me which repositories to follow (owner/name, one or more) and whether to also discover every repository my token can see, limited to one organization. Suggest the current repository as the default. Repositories are flags of `mitoshi serve`: `--repo owner/name` (repeat it), `--org <owner>` to limit discovery, `--discover=false` to follow only the --repo list. Show me the exact command, for example `mitoshi serve --repo owner/name --open`, and tell me to run it myself. Do not start it for me.',
  '4. Sampler. Ask which workflows should report CPU, memory and disk per step. In each chosen job, add the first block as the first step and the second block as the last step, and change nothing else:',
  '',
  '   - uses: versatile-sh/mitoshi/action@main',
  '     with:',
  '       setup-go: "true"',
  '',
  '   - uses: versatile-sh/mitoshi/action@main',
  '     if: always()',
  '     with:',
  '       command: stop',
  '',
  '   Commit on a branch and open a pull request. Tell me to pin the action to a commit SHA before merging.',
  '5. MCP server. Run `claude mcp add mitoshi -- mitoshi mcp`. For another MCP client, add a server named mitoshi with command `mitoshi` and args ["mcp"].',
  '6. Verify. Ask me for the URL of one finished run, then run `mitoshi analyze <run-url> --format md` and show me the result. Say which steps are done and which are left.',
  '',
  'More detail: https://raw.githubusercontent.com/versatile-sh/mitoshi/main/skills/mitoshi-setup/SKILL.md',
].join('\n')
