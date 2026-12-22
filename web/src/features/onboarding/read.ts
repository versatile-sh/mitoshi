import { isPlainRecord } from '../../lib/record'
import { num, str } from '../../model/read'

export type RateLimit = { limit: number; remaining: number; reset: string }

export type GithubStatus = {
  source: string
  connected: boolean
  scopes: string[] | null
  rate: RateLimit | null
  problem: string
}

const readRate = (v: unknown): RateLimit | null =>
  isPlainRecord(v) && num(v['limit']) > 0
    ? { limit: num(v['limit']), remaining: num(v['remaining']), reset: str(v['reset']) }
    : null

/** Reads the `github` object of GET /api/setup; null when the server does not report it. */
export const readGithubStatus = (body: unknown): GithubStatus | null => {
  const gh = isPlainRecord(body) ? body['github'] : null
  if (!isPlainRecord(gh) || typeof gh['connected'] !== 'boolean') return null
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

const leads: Record<string, string> = {
  bad_credentials: 'GitHub rejected the token. It may be expired or revoked.',
  rate_limited: 'GitHub is not answering until the rate limit resets.',
  unreachable:
    'Mitoshi could not reach GitHub. Check the network, or the --api-url of a GitHub Enterprise Server.',
}

/** Why GitHub is not connected, in one or two sentences. */
export const missingLead = (status: Pick<GithubStatus, 'source' | 'problem'>): string =>
  status.source === 'none'
    ? 'Mitoshi found no token in MITOSHI_TOKEN, GH_TOKEN, GITHUB_TOKEN or gh auth token.'
    : (leads[status.problem] ?? 'The token does not work.')

export const repoScopeMissing = (scopes: string[] | null): boolean =>
  scopes !== null && !scopes.includes('repo') && !scopes.includes('public_repo')
