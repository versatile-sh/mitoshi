import type { Page, Route } from '@playwright/test'

/** How far one repository is: `idle` is one that was read and has no run. */
export type Reading = 'waiting' | 'listed' | 'read' | 'refused' | 'idle'

/** A local server with a scripted GitHub behind it, for what no sample data shows: a repository answers when the test says so, and `slowMs` is how long the overview and each list of runs take. `refreshed` is what a person asked for with the button, without the look that a page takes by itself when it opens. */
export type GithubServer = {
  repos: Map<string, Reading>
  refreshed: string[][]
  added: string[]
  connected: boolean
  slowMs: { overview: number; runs: number }
}

const AT = new Date().toISOString()
const RUNS = 3

const runOf = (repo: string, i: number, jobs: boolean) => ({
  provider: 'github',
  repo,
  id: 1000 + i,
  attempt: 1,
  number: i + 1,
  workflow: 'ci',
  branch: 'main',
  event: 'push',
  title: `Change ${i + 1} of ${repo}`,
  actor: 'dev',
  url: `https://github.com/${repo}/actions/runs/${1000 + i}`,
  status: 'completed',
  conclusion: 'success',
  created_at: new Date(Date.now() - (i + 1) * 60_000).toISOString(),
  duration_s: 60,
  findings: 0,
  jobs_done: jobs ? 1 : 0,
  jobs_total: jobs ? 1 : 0,
  ...(jobs ? { queue_s: 12, cost_usd: 0.05 } : {}),
})

const hasRuns = (state: Reading) => state === 'listed' || state === 'read'

const runsOf = (repo: string, state: Reading | undefined) =>
  state && hasRuns(state) ? Array.from({ length: RUNS }, (_, i) => runOf(repo, i, state === 'read')) : []

const everyRunOf = (server: GithubServer, picked: readonly string[]) => {
  const asked = [...server.repos].filter(([repo]) => picked.length === 0 || picked.includes(repo))
  const runs = asked
    .flatMap(([repo, state]) => runsOf(repo, state))
    .toSorted((a, b) => b.created_at.localeCompare(a.created_at))
  const n = runs.length
  return {
    runs,
    total: n,
    found: n,
    in_range: n,
    running: 0,
    failed: 0,
    passed: n,
    repos: asked.length,
    newest: runs[0]?.created_at ?? null,
  }
}

const NO_OPTIONS = { options: [], total: 0 }

const cardOf = (repo: string, state: Reading) => {
  const runs = runsOf(repo, state)
  return {
    repo,
    provider: 'github',
    default_branch: 'main',
    health: runs.length > 0 ? 'ok' : 'unknown',
    running: 0,
    queued: 0,
    failed_24h: 0,
    runs: runs.length,
    failed_runs: 0,
    success_rate_7d: runs.length > 0 ? 100 : null,
    p50_duration_s: runs.length > 0 ? 60 : null,
    p50_trend_pct: null,
    open_prs: 0,
    sparkline: runs.map((r) => ({ run_id: r.id, duration_s: r.duration_s, conclusion: r.conclusion })),
    ...(runs[0] ? { last_run: runs[0] } : {}),
    ...(state === 'waiting' ? { unread: 'pending' } : state === 'refused' ? { unread: 'refused' } : {}),
  }
}

const syncOf = (repo: string, state: Reading) => ({
  repo,
  synced_at: hasRuns(state) ? AT : null,
  syncing: state === 'waiting' || state === 'listed',
  stored: hasRuns(state) ? RUNS : 0,
  ...(state === 'refused' ? { problem: 'http_404' } : {}),
})

const overviewOf = (server: GithubServer) => {
  const cards = [...server.repos].map(([repo, state]) => cardOf(repo, state))
  const read = [...server.repos.values()].includes('read')
  return {
    at: AT,
    repos: cards,
    summary: {
      queue_p50_s: read ? 12 : null,
      cost_usd: read ? 0.15 : null,
      cost_runs: read ? RUNS : 0,
      runs: cards.reduce((n, c) => n + c.runs, 0),
    },
  }
}

const settingsOf = (server: GithubServer) => ({
  mode: 'local',
  writable: true,
  file: '~/.config/mitoshi/mitoshi.yaml',
  file_exists: false,
  general: {
    repos: [...server.repos.keys()],
    can_follow: true,
    polling: { fast_s: 3, slow_s: 15, max_s: 3600 },
    history_runs: { value: 10, default: 10, min: 1, max: 100 },
  },
  detectors: [],
  data: { store: { kind: 'memory', path: '' }, caches: [] },
  tokens: {
    github: { source: server.connected ? 'gh' : 'none', configured: server.connected, scopes: [] },
    ingest: { configured: false, path: '', can_rotate: false },
  },
})

const configOf = (server: GithubServer) => {
  const states = [...server.repos.values()]
  return {
    mode: 'local',
    sync: 'on-demand',
    repos: [...server.repos.keys()],
    user: null,
    linked: true,
    sampler: false,
    features: { prs: true, logs: true, diagnosis: true, graph: true },
    dashboard: { panels: [] },
    ...(states.length > 0 && states.every((s) => s === 'waiting') ? { unread: true } : {}),
  }
}

const answer = (server: GithubServer, route: Route): unknown => {
  const request = route.request()
  const url = new URL(request.url())
  const repo = url.searchParams.get('repo') ?? ''
  switch (`${request.method()} ${url.pathname.replace(/^\/api\//, '')}`) {
    case 'GET config':
      return configOf(server)
    case 'GET sync':
      return [...server.repos].map(([name, state]) => syncOf(name, state))
    case 'GET overview':
      return overviewOf(server)
    case 'GET runs':
      return runsOf(repo, server.repos.get(repo))
    case 'GET fleet/runs':
      return everyRunOf(server, url.searchParams.getAll('repo'))
    case 'GET fleet/options':
      return { workflow: NO_OPTIONS, branch: NO_OPTIONS, event: NO_OPTIONS, actor: NO_OPTIONS }
    case 'GET settings':
      return settingsOf(server)
    case 'GET github/status':
      return { connected: server.connected, source: server.connected ? 'gh' : 'none', scopes: [] }
    case 'PATCH settings': {
      const patch = request.postDataJSON() as { general?: { repos?: { add?: string[] } } }
      for (const name of patch.general?.repos?.add ?? []) {
        server.added.push(name)
        server.repos.set(name, 'waiting')
      }
      return settingsOf(server)
    }
    case 'POST refresh': {
      if (!url.searchParams.has('look')) server.refreshed.push(repo === '' ? [] : repo.split(','))
      return [...server.repos].map(([name, state]) => syncOf(name, state))
    }
    default:
      return undefined
  }
}

/** Answers every API call of `page` from `repos`, which the test moves on as GitHub would. */
export const startGithubServer = async (
  page: Page,
  repos: Record<string, Reading>,
  connected = true,
): Promise<GithubServer> => {
  const server: GithubServer = {
    repos: new Map(Object.entries(repos)),
    refreshed: [],
    added: [],
    connected,
    slowMs: { overview: 0, runs: 0 },
  }
  await page.route('**/api/**', async (route) => {
    const json = answer(server, route)
    const { overview, runs } = server.slowMs
    const { pathname } = new URL(route.request().url())
    const isList = pathname === '/api/runs' || pathname === '/api/fleet/runs'
    const wait = pathname === '/api/overview' ? overview : isList ? runs : 0
    if (wait > 0) await new Promise((done) => setTimeout(done, wait))
    return json === undefined
      ? route.fulfill({ status: 404, json: { title: 'Not Found', status: 404 } })
      : route.fulfill({ json })
  })
  return server
}
