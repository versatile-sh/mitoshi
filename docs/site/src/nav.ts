/** A page of the docs. `title` stands on the page and `seoTitle` in a search result; `{sentence}` in a description is the one sentence of `family.ts`. */
export type Entry = {
  slug: string;
  icon: string;
  source: string;
  title?: string;
  seoTitle?: string;
  description?: string;
  section?: string;
  kind?: 'schema';
};

export type Group = { id: string; title: string; icon: string; open?: boolean; entries: Entry[] };

/** The documentation map: each group is a folder of the sidebar, each entry one repository file rendered as a page. An entry keeps to one line, whose day git knows. */
export const groups: Group[] = [
  {
    id: 'start',
    title: 'Getting started',
    icon: 'RocketLaunch',
    open: true,
    entries: [
      { slug: 'what-is-mitoshi', icon: 'Info', source: 'docs/guide/01-what-is-mitoshi.md', seoTitle: 'What is Mitoshi? A dashboard for GitHub Actions', description: '{sentence} Here is what you see and how it runs.' },
      { slug: 'quick-start-local', icon: 'Laptop', source: 'docs/guide/02-quick-start-local.md', title: 'Quick start (local)', seoTitle: 'Quick start: see your GitHub Actions runs · Mitoshi', description: 'Install Mitoshi with one command, give it a GitHub token and start it: your own GitHub Actions runs open in the browser in a few minutes.' },
      { slug: 'quick-start-team', icon: 'UsersThree', source: 'docs/guide/20-quick-start-team.md', title: 'Quick start (team)', seoTitle: 'Self-hosted GitHub Actions dashboard for a team · Mitoshi', description: 'One Mitoshi for your whole organization: two lines of configuration, one command, and people sign in with their GitHub account.' },
      { slug: 'local-runs', icon: 'Terminal', source: 'docs/guide/05-local-runs.md', seoTitle: 'Run the steps of a GitHub Actions job locally · Mitoshi', description: 'mitoshi run executes a command, several steps or a job of a workflow file on your machine and records it, so you read it on the same pages as a run on GitHub.' },
      { slug: 'sampler', icon: 'Gauge', source: 'docs/guide/04-sampler-action.md', title: 'Add the sampler', seoTitle: 'CPU and memory per step in GitHub Actions · Mitoshi', description: 'Put a small program into a job that measures the CPU, memory and disk of every step, with the permissions it needs.' },
      { slug: 'troubleshooting', icon: 'Wrench', source: 'docs/guide/13-troubleshooting.md', seoTitle: 'Troubleshooting Mitoshi: empty pages, tokens, sign-in', description: 'What to do when Mitoshi does not start, a page stays empty, CPU and memory are missing or the team server turns somebody away.' },
      { slug: 'faq', icon: 'Question', source: 'docs/guide/24-faq.md', title: 'FAQ', seoTitle: 'Mitoshi FAQ: permissions, history, agents, upgrades', description: 'Short answers on workflow changes, GitHub permissions, idle repositories, history, agents, sign-in and upgrades, each with the page that holds the detail.' },
    ],
  },
  {
    id: 'guides',
    title: 'Guides',
    icon: 'BookOpen',
    entries: [
      { slug: 'portal', icon: 'AppWindow', source: 'docs/guide/03-the-portal.md', seoTitle: 'Tour of the GitHub Actions dashboard · Mitoshi', description: 'The portal is the dashboard in your browser: pull requests, runs, failures, insights, tests, trends, cost and logs of the repositories you follow.' },
      { slug: 'detectors-and-diagnosis', icon: 'Stethoscope', source: 'docs/guide/09-detectors-and-diagnosis.md', seoTitle: 'Why a GitHub Actions run is slow or failed · Mitoshi', description: 'A detector compares a run with an ideal or with earlier runs and says what to change. The diagnosis cuts the failures out of the log of a failed job.' },
      { slug: 'alerting', icon: 'BellRinging', source: 'docs/guide/21-alerting.md', seoTitle: 'GitHub Actions alerts in Slack and Teams · Mitoshi', description: 'Alerting shows which rules turn a run into a finding and where Mitoshi sends it: Slack, Microsoft Teams, a webhook or an incident tool, set in mitoshi.yaml.' },
      { slug: 'data-sources', icon: 'Database', source: 'docs/guide/22-data-sources.md', title: 'Data sources and integrations', seoTitle: 'Webhooks or polling for GitHub Actions · Mitoshi', description: 'Mitoshi reads a run by polling the GitHub API or from a webhook delivery. The view is the same; the cost to your GitHub quota is not.' },
      { slug: 'settings', icon: 'GearSix', source: 'docs/guide/23-settings.md', seoTitle: 'Settings: repositories, detection, connections · Mitoshi', description: 'Settings has four tabs: General, Detection, Connections and Security. Changes to repositories, polling and detectors go to mitoshi.yaml and apply at once.' },
      { slug: 'ci-cost', icon: 'CurrencyDollar', source: 'docs/guide/25-ci-cost.md', title: 'CI cost', seoTitle: 'What GitHub Actions minutes cost · Mitoshi', description: 'CI cost turns the completed runs of a time range into billable minutes and dollars per repository, workflow and runner class, with prices you can edit.' },
      { slug: 'vtc', icon: 'ListChecks', source: 'docs/guide/26-vtc.md', title: 'vtc', seoTitle: 'vtc test runs in Mitoshi: cache, flaky tests, timings', description: 'Send vtc run records through the sampler, read cache and flaky data in Insights, and hand timings back to vtc for shard balance.' },
      { slug: 'end-to-end-tests', icon: 'ListChecks', source: 'docs/guide/27-end-to-end-tests.md', title: 'Test results', seoTitle: 'Playwright and Cypress results from CI · Mitoshi', description: 'Read the tests of every stack from workflow artifacts: causes, what a change did, shards, the media of browser suites and the history of each test.' },
      { slug: 'export', icon: 'ChartLine', source: 'docs/EXPORT.md', title: 'Export to Grafana and OTLP', seoTitle: 'GitHub Actions metrics in Grafana and OTLP · Mitoshi', description: 'Mitoshi exports CI metrics to Prometheus and traces over OTLP, opens alerts in incident tools, and brings a Grafana dashboard with alert rules.' },
      { slug: 'cli-tui-mcp', icon: 'TerminalWindow', source: 'docs/guide/10-cli-tui-mcp.md', seoTitle: 'Mitoshi CLI: every command, flag and MCP tool', description: 'Every mitoshi command with its flags and defaults: serve, watch, analyze, run and server, the keys of the terminal dashboard and the read-only MCP tools.' },
      { slug: 'terminal-dashboard', icon: 'Monitor', source: 'docs/TUI.md', seoTitle: 'GitHub Actions in the terminal · Mitoshi', description: 'mitoshi tui shows your GitHub Actions runs live in the terminal: a list of runs, then the jobs, steps and findings of one, all with the keyboard.' },
    ],
  },
  {
    id: 'concepts',
    title: 'Concepts',
    icon: 'Compass',
    entries: [
      { slug: 'concepts', icon: 'Lightbulb', source: 'docs/guide/14-concepts.md', seoTitle: 'Runs, jobs, steps and findings explained · Mitoshi', description: 'The words Mitoshi uses, in the order a run produces them: run, job, step, sample, finding and failure, then flaky tests, scope and data sources.' },
    ],
  },
  {
    id: 'agents',
    title: 'Agents',
    icon: 'Robot',
    entries: [
      { slug: 'agents-and-mcp', icon: 'PlugsConnected', source: 'docs/guide/15-agents.md', seoTitle: 'MCP server for GitHub Actions runs · Mitoshi', description: 'The read-only MCP tools, how to register the server in Claude Code, Claude Desktop, Cursor and VS Code, the setup skill and the setup prompt.' },
      { slug: 'agent-task-guides', icon: 'ListChecks', source: 'docs/guide/17-agent-task-guides.md', seoTitle: 'Let an agent follow a GitHub Actions check · Mitoshi', description: 'Follow a pull request check, find the longest path of a run and rebalance shards with the read-only MCP tools: the calls, the answer shapes and when to stop.' },
      { slug: 'ai-assistant', icon: 'Sparkle', source: 'docs/guide/18-ai-assistant.md', seoTitle: 'AI assistant for your GitHub Actions runs · Mitoshi', description: 'The optional assistant: off by default, the read-only tools it uses, untrusted log handling, and the operator and organization switches that turn it on.' },
    ],
  },
  {
    id: 'config',
    title: 'Configuration',
    icon: 'SlidersHorizontal',
    entries: [
      { slug: 'configuration', icon: 'Gear', source: 'docs/guide/08-configuration.md', seoTitle: 'Configure Mitoshi with mitoshi.yaml', description: 'Mitoshi works without a configuration. A mitoshi.yaml tunes thresholds, adds your own rules and detectors, sends alerts and lays out the dashboard.' },
      { slug: 'config-reference', icon: 'ListDashes', source: 'docs/CONFIG.md', title: 'Configuration reference', seoTitle: 'mitoshi.yaml reference: every key and default · Mitoshi', description: 'Every section of mitoshi.yaml with its keys, defaults and an example: thresholds, rules, detectors, sinks, exports, tests, issues, badges and polling.' },
      { slug: 'schema', icon: 'BracketsCurly', source: 'docs/config.schema.json', title: 'Configuration schema', seoTitle: 'JSON Schema of mitoshi.yaml · Mitoshi', kind: 'schema', description: 'Every key of mitoshi.yaml with its type, default, allowed values and meaning, generated from the JSON Schema that completes the file in your editor.' },
    ],
  },
  {
    id: 'reference',
    title: 'Reference',
    icon: 'Books',
    entries: [
      { slug: 'api', icon: 'Code', source: 'docs/guide/11-api.md', title: 'HTTP API', seoTitle: 'HTTP API for GitHub Actions runs and analyses · Mitoshi', description: 'Call the same JSON API that the dashboard uses: runs, analyses, diagnosis, logs, tests, trends and cost, with its errors and how a call is authorized.' },
      { slug: 'contract', icon: 'FileText', source: 'docs/CONTRACT.md', title: 'Contract', seoTitle: 'Contract: packages, commands, API and transport · Mitoshi', description: 'How the packages of Mitoshi fit together: what each one owns, the commands, the HTTP API, the sample transport, the detectors and the rules for contributors.' },
      { slug: 'diagnosis', icon: 'Bug', source: 'docs/DIAGNOSIS.md', title: 'Logs and diagnosis', seoTitle: 'How a failed job log becomes a diagnosis · Mitoshi', description: 'How a failed job log becomes a list of failures with a hint: endpoints, parsers, flaky marking and delivery issues.' },
      { slug: 'dependencies', icon: 'Cube', source: 'docs/DEPENDENCIES.md', seoTitle: 'Dependencies and their licences · Mitoshi', description: 'The direct dependencies of Mitoshi with their version, licence and the decision to keep each one; the SBOMs of a release cover everything else.' },
      { slug: 'validation', icon: 'CheckCircle', source: 'docs/VALIDATION.md', seoTitle: 'Validation: how each behaviour is checked · Mitoshi', description: 'The acceptance matrix of Mitoshi: what each behaviour needs, the command that checks it and the result you must see, with light workloads only.' },
      { slug: 'end-to-end-kit', icon: 'FlowArrow', source: 'docs/E2E.md', title: 'End-to-end kit', seoTitle: 'Test workflows that prove each feature · Mitoshi', description: 'How to prove each feature of Mitoshi on real GitHub Actions runs: workflows that produce each case on purpose and a verifier that prints a pass or fail table.' },
    ],
  },
  {
    id: 'deploy',
    title: 'Deploy and operate',
    icon: 'CloudArrowUp',
    entries: [
      { slug: 'deploy', icon: 'Rocket', source: 'docs/DEPLOY.md', title: 'Deploy Mitoshi', seoTitle: 'Deploy Mitoshi: Docker Compose, Helm, systemd', description: 'Run Mitoshi locally, on one host with Postgres, or on Kubernetes with Helm, with configuration and prerequisites.' },
      { slug: 'team-server', icon: 'HardDrives', source: 'docs/guide/06-team-server.md', seoTitle: 'Run a team server for GitHub Actions · Mitoshi', description: 'A team server is one shared Mitoshi: it takes GitHub webhooks, keeps history, signs people in, checks access per repository and writes an audit log.' },
      { slug: 'upgrades', icon: 'ArrowCircleUp', source: 'docs/DEPLOY.md', section: 'Upgrades', title: 'Upgrade Mitoshi', seoTitle: 'Upgrade Mitoshi: back up, roll out, check', description: 'To upgrade Mitoshi, back up Postgres, roll out the new image or binary and check readiness. Migrations run at start and only go forward.' },
      { slug: 'backups', icon: 'Archive', source: 'docs/DEPLOY.md', section: 'Backup and restore', title: 'Backup and restore', seoTitle: 'Backup and restore of the team server · Mitoshi', description: 'What to back up on a team server, the mitoshi backup and restore commands, RPO and RTO, and a quarterly restore drill.' },
    ],
  },
  {
    id: 'security',
    title: 'Security',
    icon: 'ShieldCheck',
    entries: [
      { slug: 'enterprise', icon: 'Buildings', source: 'docs/guide/19-enterprise.md', title: 'Mitoshi for enterprise', seoTitle: 'Mitoshi for enterprise: sign-in, audit, retention', description: 'Identity, access, audit, retention, supply chain and deployment controls of the team server, each with where it is specified, and what is not claimed.' },
      { slug: 'security-and-verification', icon: 'Shield', source: 'docs/guide/12-security-and-verification.md', seoTitle: 'What Mitoshi does with your data and your token', description: 'What Mitoshi does with your data: the GitHub token stays in the process, text from CI is untrusted, and writing to GitHub is off until you turn it on.' },
      { slug: 'auth-and-access', icon: 'SignIn', source: 'docs/guide/07-auth-and-access.md', seoTitle: 'Sign-in and repository access · Mitoshi', description: 'People sign in to the team server with GitHub or your identity provider, and see a repository only when GitHub and your policy both allow it.' },
      { slug: 'sign-in-providers-and-bindings', icon: 'IdentificationBadge', source: 'docs/AUTH.md', title: 'Sign-in providers and bindings', seoTitle: 'Okta, Entra, Keycloak and Google sign-in · Mitoshi', description: 'People sign in to the team server with GitHub, Okta, Keycloak, Entra, Google or any OIDC provider; bindings turn their groups and teams into roles.' },
      { slug: 'authorization-model', icon: 'Lock', source: 'docs/AUTHZ.md', seoTitle: 'Authorization model: who sees which repository · Mitoshi', description: 'On the team server a person sees a repository only when GitHub lets them read it and the policy allows the action. The default answer is no.' },
      { slug: 'security-model', icon: 'ShieldWarning', source: 'docs/SECURITY-MODEL.md', seoTitle: 'Security model: data, permissions, threats · Mitoshi', description: 'What Mitoshi reads and keeps, for how long, which permissions each mode needs, how tokens are handled and which threats the design answers.' },
      { slug: 'governance', icon: 'ListMagnifyingGlass', source: 'docs/GOVERNANCE.md', seoTitle: 'Governance: audit, retention, policy, compliance · Mitoshi', description: 'Audit log filters and export, the hash chain, retention sweeps, policy and the compliance page of the team server.' },
      { slug: 'verify-a-release', icon: 'SealCheck', source: 'docs/VERIFY.md', seoTitle: 'Verify a release: checksums, signatures, SBOMs · Mitoshi', description: 'How to check a release of Mitoshi: the checksums, the signatures, the provenance and the SBOMs, with each command. No release is published yet.' },
      { slug: 'homologation', icon: 'ClipboardText', source: 'docs/SECURITY-HOMOLOGATION.md', title: 'Security homologation checklist', description: 'A checklist of controls with the source check and the evidence each one needs, and what stays with the operator.' },
    ],
  },
  {
    id: 'releases',
    title: 'Releases',
    icon: 'Tag',
    entries: [
      { slug: 'releases', icon: 'Package', source: 'docs/guide/16-releases.md', seoTitle: 'Mitoshi releases: install from source today', description: 'No release is published yet. Install Mitoshi from source today; this page says what a release will carry and how you verify it.' },
    ],
  },
];

/** The site route of one page. */
export const routeOf = (group: Group, entry: Entry): string => `/docs/${group.id}/${entry.slug}`;

/** The pages the landing page and the footer link to by name. */
export const docRoutes = {
  home: '/docs',
  what: '/docs/start/what-is-mitoshi',
  quickStart: '/docs/start/quick-start-local',
  localRuns: '/docs/start/local-runs',
  sampler: '/docs/start/sampler',
  integrations: '/docs/guides/data-sources',
  dataSources: '/docs/guides/data-sources',
  alerting: '/docs/guides/alerting',
  export: '/docs/guides/export',
  cost: '/docs/guides/ci-cost',
  deploy: '/docs/deploy/deploy',
  teamServer: '/docs/deploy/team-server',
  upgrade: '/docs/deploy/upgrades',
  backup: '/docs/deploy/backups',
  security: '/docs/security/security-and-verification',
  securityModel: '/docs/security/security-model',
  identity: '/docs/security/auth-and-access',
  authModel: '/docs/security/authorization-model',
  directory: '/docs/security/authorization-model#scim-provisioning-optional',
  dataInventory: '/docs/security/security-model#data-inventory',
  governance: '/docs/security/governance',
  retention: '/docs/security/governance#retention',
  checklist: '/docs/security/homologation',
  enterprise: '/docs/security/enterprise',
  verify: '/docs/security/verify-a-release',
  mcp: '/docs/guides/cli-tui-mcp#mcp',
  tui: '/docs/guides/terminal-dashboard',
  diagnosis: '/docs/guides/detectors-and-diagnosis',
  tuning: '/docs/guides/detectors-and-diagnosis',
  portal: '/docs/guides/portal',
  tests: '/docs/guides/end-to-end-tests',
  config: '/docs/config/configuration',
  schema: '/docs/config/schema',
  api: '/docs/reference/api',
  troubleshooting: '/docs/start/troubleshooting',
  faq: '/docs/start/faq',
  concepts: '/docs/concepts/concepts',
  agents: '/docs/agents/agents-and-mcp',
  assistant: '/docs/agents/ai-assistant',
  releases: '/docs/releases/releases',
} as const;

/** The starting points of the first page of the docs, by the id of their words in `app/messages`. */
export const starts = [
  ['local', docRoutes.quickStart],
  ['command', docRoutes.localRuns],
  ['example', '/#insights'],
  ['machine', docRoutes.sampler],
  ['team', docRoutes.deploy],
  ['agent', docRoutes.agents],
] as const;
