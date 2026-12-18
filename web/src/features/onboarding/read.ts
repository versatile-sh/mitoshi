const isRecord = (v: unknown): v is Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v)

const str = (v: unknown): string => (typeof v === 'string' ? v : '')

export type RateLimit = { limit: number; remaining: number; reset: string }

export type GithubStatus = {
  source: string
  connected: boolean
  scopes: string[] | null
  rate: RateLimit | null
  problem: string
}

const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)

const readRate = (v: unknown): RateLimit | null =>
  isRecord(v) && num(v['limit']) > 0
    ? { limit: num(v['limit']), remaining: num(v['remaining']), reset: str(v['reset']) }
    : null

/** Reads the `github` object of GET /api/setup; null when the server does not report it. */
export const readGithubStatus = (body: unknown): GithubStatus | null => {
  const gh = isRecord(body) ? body['github'] : null
  if (!isRecord(gh) || typeof gh['connected'] !== 'boolean') return null
  const scopes = gh['scopes']
  return {
    source: str(gh['source']) || 'none',
    connected: gh['connected'],
    scopes: Array.isArray(scopes) ? scopes.filter((s): s is string => typeof s === 'string') : null,
    rate: readRate(gh['rate']),
    problem: str(gh['problem']),
  }
}

export const sourceLabel = (source: string): string => {
  if (source === 'gh') return 'the GitHub CLI (gh auth token)'
  if (source === 'none' || source === '') return 'nowhere'
  return `the ${source} environment variable`
}

export const repoScopeMissing = (scopes: string[] | null): boolean =>
  scopes !== null && !scopes.includes('repo') && !scopes.includes('public_repo')
