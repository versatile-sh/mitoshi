import { isPlainRecord } from '../../lib/record'
import { num, str } from '../../model/read'
import { LOGIN_COMMAND } from './snippets'

export type RateLimit = { limit: number; remaining: number; reset: string }

export type GithubStatus = {
  source: string
  connected: boolean
  scopes: string[] | null
  rate: RateLimit | null
  noLimit: boolean
  problem: string
  tokenPage: string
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
    noLimit: gh['no_limit'] === true,
    problem: str(gh['problem']),
    tokenPage: /^https?:\/\//.test(str(gh['token_page'])) ? str(gh['token_page']) : '',
  }
}

/** The page of GitHub that lists the tokens of a person and what each may read, out of the page that makes one. */
export const tokenList = (tokenPage: string): string =>
  tokenPage.replace(/\/settings\/.*$/, '/settings/personal-access-tokens')

export const sourceLabel = (source: string): string => {
  if (source === 'gh') return 'the GitHub CLI, gh'
  if (source === 'none' || source === '') return 'nowhere'
  return `the ${source} environment variable`
}

const leads: Record<string, string> = {
  bad_credentials: 'GitHub refused the token. It may have expired or been revoked.',
  rate_limited:
    'The requests that GitHub allows in an hour are used up. It answers again when the hour is over.',
  unreachable:
    'Mitoshi could not reach GitHub. Check the network, or the --api-url of a GitHub Enterprise Server.',
}

/** Why GitHub is not connected, in one or two sentences. */
export const missingLead = (status: Pick<GithubStatus, 'source' | 'problem'>): string =>
  status.source === 'none'
    ? 'Mitoshi shows the runs that you can see on GitHub, and you are not signed in there yet.'
    : (leads[status.problem] ?? 'The token does not work.')

export type Fix = { text: string; command: { code: string; label: string } | null }

/** What to do about a GitHub that is not connected: sign in, set the variable anew, or wait. */
export const missingFix = ({ source, problem }: Pick<GithubStatus, 'source' | 'problem'>): Fix => {
  if (problem === 'unreachable' || problem === 'rate_limited')
    return { text: 'This page tries again by itself.', command: null }
  if (source === 'gh' || source === 'none' || source === '')
    return {
      text: 'Type this in a terminal, and the page goes on by itself.',
      command: { code: LOGIN_COMMAND, label: 'GitHub CLI sign-in command' },
    }
  return {
    text: `Set ${source} to a new token, then start Mitoshi again.`,
    command: { code: `export ${source}=<your token>`, label: 'token export command' },
  }
}

export const repoScopeMissing = (scopes: string[] | null): boolean =>
  scopes !== null && !scopes.includes('repo') && !scopes.includes('public_repo')
