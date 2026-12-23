import type { Tone } from '../../ui'
import type {
  AccountForm,
  AccountWire,
  ApiToken,
  TokenForm,
  TokenLimits,
  TokenScope,
  TokenStatus,
  TokenWire,
} from './types'

const REPO_LIMIT = /^[^/\s]+\/[^/\s]+$/

export const scopeLabel: Record<TokenScope, string> = {
  read: 'Read',
  ingest: 'Ingest',
  metrics: 'Metrics',
  admin: 'Admin',
}

export const scopeHint: Record<TokenScope, string> = {
  read: 'Read runs, their measurements and what to fix in them. Changes nothing.',
  ingest: 'Send measurements, as the sampler does. Reads no run.',
  metrics: 'Read /metrics for a monitoring system. Nothing else.',
  admin: 'Everything your own role allows, writes included.',
}

export const statusTone: Record<TokenStatus, Tone> = { active: 'ok', expired: 'warn', revoked: 'neutral' }

/** Splits comma or space separated repository limits, lower-cased and without repeats. */
export const parseRepos = (text: string): string[] => [
  ...new Set(
    text
      .split(/[\s,]+/)
      .map((r) => r.trim().toLowerCase())
      .filter(Boolean),
  ),
]

/** The first problem with a token form, or an empty string when it can be sent. */
export const formProblem = (form: TokenForm, limits: TokenLimits): string => {
  if (form.name.trim() === '') return 'Name the token so you can tell it apart later.'
  if (form.scopes.length === 0) return 'Choose at least one thing it may do.'
  if (form.days < 1 || form.days > limits.maxDays) return `Expiry is 1 to ${limits.maxDays} days.`
  const bad = parseRepos(form.repos).find((r) => !REPO_LIMIT.test(r))
  return bad ? `"${bad}" is not owner/name or owner/*.` : ''
}

export const toTokenWire = (form: TokenForm): TokenWire => ({
  name: form.name.trim(),
  scopes: form.scopes,
  repos: parseRepos(form.repos),
  expires_in_days: form.days,
})

export const emptyTokenForm = (limits: TokenLimits): TokenForm => ({
  name: '',
  scopes: ['read'],
  repos: '',
  days: limits.defaultDays,
})

export const toggleScope = (scopes: TokenScope[], scope: TokenScope, on: boolean): TokenScope[] =>
  (['read', 'ingest', 'metrics', 'admin'] as const).filter((s) => (s === scope ? on : scopes.includes(s)))

/** The first problem with a service account form, or an empty string. */
export const accountProblem = (form: AccountForm): string => {
  if (!/^[a-z0-9][a-z0-9_-]{0,62}$/.test(form.name.trim().toLowerCase())) {
    return 'Name: lowercase letters, digits, - or _, up to 63.'
  }
  const bad = parseRepos(form.repos).find((r) => !REPO_LIMIT.test(r))
  return bad ? `"${bad}" is not owner/name or owner/*.` : ''
}

export const toAccountWire = (form: AccountForm): AccountWire => ({
  description: form.description.trim(),
  role: form.role,
  repos: parseRepos(form.repos),
})

/** What a token row says about its end: when it expired or was revoked, or how long is left. */
export const lifeText = (t: ApiToken, now: number): string => {
  if (t.status === 'revoked') return 'Revoked'
  const left = Date.parse(t.expiresAt) - now
  if (t.status === 'expired' || left <= 0) return 'Expired'
  const days = Math.floor(left / 86_400_000)
  if (days >= 1) return `${days} d left`
  return `${Math.max(1, Math.floor(left / 3_600_000))} h left`
}
