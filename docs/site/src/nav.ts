export type Entry = {
  slug: string;
  icon: string;
  source: string;
  title?: string;
  description?: string;
  section?: string;
  kind?: 'schema';
};

export type Group = { id: string; title: string; icon: string; open?: boolean; entries: Entry[] };

/** The documentation map: each group is a folder of the sidebar, each entry one repository file rendered as a page. */
export const groups: Group[] = [
  {
    id: 'start',
    title: 'Getting started',
    icon: 'RocketLaunch',
    open: true,
    entries: [
      { slug: 'what-is-mitoshi', icon: 'Info', source: 'docs/guide/01-what-is-mitoshi.md', description: 'An open source dashboard for GitHub Actions that shows why a run was slow and why it failed.' },
      { slug: 'quick-start-local', icon: 'Laptop', source: 'docs/guide/02-quick-start-local.md', title: 'Quick start (local)', description: 'See your own runs in the browser, on 127.0.0.1:7788, in a few minutes.' },
      { slug: 'quick-start-team', icon: 'UsersThree', source: 'docs/guide/20-quick-start-team.md', title: 'Quick start (team)', description: 'One Mitoshi for your whole organization: two lines of configuration, one command, and people sign in with their GitHub account.' },
      { slug: 'local-runs', icon: 'Terminal', source: 'docs/guide/05-local-runs.md', description: 'Run commands or a job of a workflow on your machine with mitoshi run and see them on the same pages.' },
      { slug: 'sampler', icon: 'Gauge', source: 'docs/guide/04-sampler-action.md', title: 'Add the sampler', description: 'Put a small program into a job that measures the CPU, memory and disk of every step, with the permissions it needs.' },
      { slug: 'troubleshooting', icon: 'Wrench', source: 'docs/guide/13-troubleshooting.md', description: 'What to do when Mitoshi does not start, a page stays empty, CPU and memory are missing or the team server turns somebody away.' },
      { slug: 'faq', icon: 'Question', source: 'docs/guide/24-faq.md', title: 'FAQ', description: 'Short answers on workflow changes, GitHub permissions, idle repositories, history, agents, sign-in and upgrades, each with the page that holds the detail.' },
    ],
  },
  {
    id: 'guides',
    title: 'Guides',
    icon: 'BookOpen',
    entries: [
      { slug: 'portal', icon: 'AppWindow', source: 'docs/guide/03-the-portal.md', description: 'A tour of the portal pages: pipelines, pull requests, a run, insights, failures, logs explorer and trends.' },
      { slug: 'detectors-and-diagnosis', icon: 'Stethoscope', source: 'docs/guide/09-detectors-and-diagnosis.md', description: 'The detector catalog, how findings are compared with an ideal, and how failed jobs become diagnoses.' },
      { slug: 'alerting', icon: 'BellRinging', source: 'docs/guide/21-alerting.md', description: 'The Alerting page: rules, destinations and what both did lately, and the mitoshi.yaml keys behind each.' },
      { slug: 'data-sources', icon: 'Database', source: 'docs/guide/22-data-sources.md', title: 'Data sources and integrations', description: 'Webhook, active, idle and no-Actions states per repository, what each costs the GitHub quota, and the Integrations page.' },
      { slug: 'integrations', icon: 'PlugsConnected', source: 'docs/guide/32-integrations.md', description: 'Every tool Mitoshi reads from or sends to, by group: runs, tests, sign-in, alerts, metrics and agents, each with the page that sets it up.' },
      { slug: 'settings', icon: 'GearSix', source: 'docs/guide/23-settings.md', description: 'The Settings tabs, what each one changes and where the change is written.' },
      { slug: 'ci-cost', icon: 'CurrencyDollar', source: 'docs/guide/25-ci-cost.md', title: 'CI cost', description: 'Billable minutes and cost per repository, workflow and runner class, the editable price table and its CSV export.' },
      { slug: 'vtc', icon: 'ListChecks', source: 'docs/guide/26-vtc.md', title: 'vtc', description: 'Send vtc run records through the sampler, read cache and flaky data in Insights, and hand timings back to vtc for shard balance.' },
      { slug: 'end-to-end-tests', icon: 'ListChecks', source: 'docs/guide/27-end-to-end-tests.md', title: 'Test results', description: 'Read the tests of every stack from workflow artifacts: causes, what a change did, shards, the media of browser suites and the history of each test.' },
      { slug: 'tuning', icon: 'Gauge', source: 'docs/guide/28-tuning.md', title: 'What to change', description: 'What to change first, where the time of a pipeline goes, what a change would do, runner sizes, caches, waste, and the YAML of each suggestion.' },
      { slug: 'delivery', icon: 'Rocket', source: 'docs/guide/29-delivery.md', title: 'Delivery', description: 'Deployment frequency, lead time for changes, change failure rate and time to restore, with the list each figure was counted from.' },
      { slug: 'interface-and-accessibility', icon: 'AppWindow', source: 'docs/guide/30-interface-and-accessibility.md', title: 'Interface and accessibility', description: 'Which controls of your interface the browser tests use, and which accessibility problems the tested pages have, from files the tests leave as artifacts.' },
      { slug: 'extensions', icon: 'PlugsConnected', source: 'docs/guide/31-extensions.md', description: 'A folder that adds detectors, test readers, destinations of alerts, panels, runner prices or links to Mitoshi: how to write, check and install one.' },
      { slug: 'export', icon: 'ChartLine', source: 'docs/EXPORT.md', title: 'Export to Grafana and OTLP', description: 'Prometheus metrics, OTLP traces, incident tools and the Grafana dashboard and alert rules.' },
      { slug: 'cli-tui-mcp', icon: 'TerminalWindow', source: 'docs/guide/10-cli-tui-mcp.md', description: 'Every mitoshi command and flag, the terminal dashboard keys and the tools of the read-only MCP server.' },
      { slug: 'terminal-dashboard', icon: 'Monitor', source: 'docs/TUI.md', description: 'The screens and keys of mitoshi tui, the live terminal view of runs and findings.' },
    ],
  },
  {
    id: 'concepts',
    title: 'Concepts',
    icon: 'Compass',
    entries: [
      { slug: 'concepts', icon: 'Lightbulb', source: 'docs/guide/14-concepts.md', description: 'Runs, jobs, steps, samples, findings, insights, fleet and repository scope, local and team, polling and webhooks.' },
    ],
  },
  {
    id: 'agents',
    title: 'Agents',
    icon: 'Robot',
    entries: [
      { slug: 'agents-and-mcp', icon: 'PlugsConnected', source: 'docs/guide/15-agents.md', description: 'The read-only MCP tools, how to register the server in Claude Code, Claude Desktop, Cursor and VS Code, the setup skill and the setup prompt.' },
      { slug: 'agent-task-guides', icon: 'ListChecks', source: 'docs/guide/17-agent-task-guides.md', description: 'Follow a pull request check, find the longest path of a run and rebalance shards with the read-only MCP tools: the calls, the answer shapes and when to stop.' },
      { slug: 'ai-assistant', icon: 'Sparkle', source: 'docs/guide/18-ai-assistant.md', description: 'The optional assistant: off by default, the read-only tools it uses, untrusted log handling, and the operator and organization switches that turn it on.' },
    ],
  },
  {
    id: 'config',
    title: 'Configuration',
    icon: 'SlidersHorizontal',
    entries: [
      { slug: 'configuration', icon: 'Gear', source: 'docs/guide/08-configuration.md', description: 'Tune thresholds, rules, external detectors, destinations and the dashboard with mitoshi.yaml.' },
      { slug: 'which-repositories-appear', icon: 'ListChecks', source: 'docs/guide/33-which-repositories-appear.md', description: 'Choose the repositories that Mitoshi shows on your machine, and see when it asks GitHub, how much of your limit it uses and what it keeps.' },
      { slug: 'config-reference', icon: 'ListDashes', source: 'docs/CONFIG.md', title: 'Configuration reference', description: 'Every section of mitoshi.yaml with its keys, defaults and an example.' },
      { slug: 'schema', icon: 'BracketsCurly', source: 'docs/config.schema.json', title: 'Configuration schema', kind: 'schema', description: 'Every key of mitoshi.yaml with its type, default, allowed values and meaning, generated from the JSON Schema.' },
      { slug: 'extension-schema', icon: 'BracketsCurly', source: 'docs/extension.schema.json', title: 'Extension schema', kind: 'schema', description: 'Every key of extension.yaml, the file that makes a folder an extension, with its type, limits and meaning.' },
    ],
  },
  {
    id: 'reference',
    title: 'Reference',
    icon: 'Books',
    entries: [
      { slug: 'api', icon: 'Code', source: 'docs/guide/11-api.md', title: 'HTTP API', description: 'Call the same JSON API the portal uses: runs, analyses, diagnosis, logs and overview.' },
      { slug: 'contract', icon: 'FileText', source: 'docs/CONTRACT.md', title: 'Contract', description: 'The packages, signatures, commands, HTTP API, sample transport and detectors of Mitoshi.' },
      { slug: 'diagnosis', icon: 'Bug', source: 'docs/DIAGNOSIS.md', title: 'Logs and diagnosis', description: 'How a failed job log becomes a list of failures with a hint: endpoints, parsers, flaky marking and delivery issues.' },
      { slug: 'dependencies', icon: 'Cube', source: 'docs/DEPENDENCIES.md', description: 'The reviewed direct dependencies of the application and how the release SBOMs cover the rest.' },
      { slug: 'replays', icon: 'Play', source: 'docs/REPLAY.md', description: 'The model of a replay, the files it is read from, how a page is made safe to show, and the script that records any browser suite.' },
      { slug: 'validation', icon: 'CheckCircle', source: 'docs/VALIDATION.md', description: 'The acceptance matrix of Mitoshi with light workloads, and how each row is checked.' },
      { slug: 'end-to-end-kit', icon: 'FlowArrow', source: 'docs/E2E.md', title: 'End-to-end kit', description: 'Synthetic workflows that produce each case on purpose and a verifier that prints a pass or fail table.' },
    ],
  },
  {
    id: 'deploy',
    title: 'Deploy and operate',
    icon: 'CloudArrowUp',
    entries: [
      { slug: 'deploy', icon: 'Rocket', source: 'docs/DEPLOY.md', title: 'Deploy Mitoshi', description: 'Run Mitoshi locally, on one host with Postgres, or on Kubernetes with Helm, with configuration and prerequisites.' },
      { slug: 'team-server', icon: 'HardDrives', source: 'docs/guide/06-team-server.md', description: 'Run one shared Mitoshi for a team: webhooks, a read-only GitHub App, storage, sign-in and the audit log.' },
      { slug: 'upgrades', icon: 'ArrowCircleUp', source: 'docs/DEPLOY.md', section: 'Upgrades', title: 'Upgrade Mitoshi', description: 'Back up, roll out the new image or binary, let the forward-only migrations run and check readiness.' },
      { slug: 'backups', icon: 'Archive', source: 'docs/DEPLOY.md', section: 'Backup and restore', title: 'Backup and restore', description: 'What to back up on a team server, the mitoshi backup and restore commands, RPO and RTO, and a quarterly restore drill.' },
    ],
  },
  {
    id: 'security',
    title: 'Security',
    icon: 'ShieldCheck',
    entries: [
      { slug: 'enterprise', icon: 'Buildings', source: 'docs/guide/19-enterprise.md', title: 'Mitoshi for enterprise', description: 'Identity, access, audit, retention, supply chain and deployment controls of the team server, each with where it is specified, and what is not claimed.' },
      { slug: 'security-and-verification', icon: 'Shield', source: 'docs/guide/12-security-and-verification.md', description: 'What Mitoshi reads and stores, how releases are verified and where to report a vulnerability.' },
      { slug: 'auth-and-access', icon: 'SignIn', source: 'docs/guide/07-auth-and-access.md', description: 'How sign-in, single sign-on and repository access work in the team server.' },
      { slug: 'sign-in-providers-and-bindings', icon: 'IdentificationBadge', source: 'docs/AUTH.md', title: 'Sign-in providers and bindings', description: 'Providers and presets, role bindings, session refresh and lifetime, shared session state and terminal sign-in.' },
      { slug: 'identity-providers', icon: 'IdentificationBadge', source: 'docs/AUTH-PROVIDERS.md', title: 'Identity providers', description: 'The exact fields to fill at Okta, Keycloak, Microsoft Entra ID, Google and ten more, and the check that tests them before anybody signs in.' },
      { slug: 'authorization-model', icon: 'Lock', source: 'docs/AUTHZ.md', description: 'Who may see which repository in the team server, how the policy is checked and the bypasses it blocks.' },
      { slug: 'security-model', icon: 'ShieldWarning', source: 'docs/SECURITY-MODEL.md', description: 'The data inventory, permissions per mode, token handling, tenant isolation, retention and the threat model.' },
      { slug: 'governance', icon: 'ListMagnifyingGlass', source: 'docs/GOVERNANCE.md', description: 'Audit log filters and export, the hash chain, retention sweeps, policy and the compliance page of the team server.' },
      { slug: 'verify-a-release', icon: 'SealCheck', source: 'docs/VERIFY.md', description: 'Check the checksums, signatures, provenance attestations and SBOMs of a Mitoshi release.' },
      { slug: 'homologation', icon: 'ClipboardText', source: 'docs/SECURITY-HOMOLOGATION.md', title: 'Security homologation checklist', description: 'A checklist of controls with the source check and the evidence each one needs, and what stays with the operator.' },
    ],
  },
  {
    id: 'releases',
    title: 'Releases',
    icon: 'Tag',
    entries: [
      { slug: 'releases', icon: 'Package', source: 'docs/guide/16-releases.md', description: 'No release is published yet: install from source today, and what a release will carry and how you verify it.' },
    ],
  },
];

/** The site route of one page. */
export const routeOf = (group: Group, entry: Entry): string => `/docs/${group.id}/${entry.slug}`;

/** The folder addresses of the sidebar and the first page each one opens, so a group address never ends in a 404. */
export const groupRedirects: Record<string, string> = Object.fromEntries(groups.map((g) => [`/docs/${g.id}`, routeOf(g, g.entries[0]!)]));

/** The pages the landing page and the footer link to by name. */
export const docRoutes = {
  home: '/docs',
  what: '/docs/start/what-is-mitoshi',
  quickStart: '/docs/start/quick-start-local',
  localRuns: '/docs/start/local-runs',
  sampler: '/docs/start/sampler',
  integrations: '/docs/guides/integrations',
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
  identity: '/docs/security/identity-providers',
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
  tuning: '/docs/guides/tuning',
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
