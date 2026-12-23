import type { AppConfig } from '../../model/types'
import { str } from '../../model/read'
import { isPlainRecord } from '../../lib/record'
import { own } from '../../lib/own'

export type AuthProvider = { id: string; kind: string; name: string; url: string }

const LOGIN_PREFIX = '/auth/login/'

const readProvider = (v: unknown): AuthProvider | null => {
  if (!isPlainRecord(v)) return null
  const id = str(v['id'])
  const url = str(v['login_url'])
  if (!id || !url.startsWith(LOGIN_PREFIX) || url.includes('//', 1)) return null
  return { id, kind: str(v['kind']) || 'oidc', name: str(v['display_name']) || id, url }
}

/** Narrows `GET /api/auth/providers`; entries with a login URL outside `/auth/login/` are dropped. */
export const readProviders = (body: unknown): AuthProvider[] =>
  Array.isArray(body) ? body.map(readProvider).filter((p): p is AuthProvider => p !== null) : []

/** What the server put on the address of the sign-in page after an attempt that did not work. */
export type LoginSaid = { error?: string; reason?: string; provider?: string; request?: string }

const errorText: Record<string, string> = {
  login_failed: 'Sign-in did not finish. Try again. If it goes on, tell an administrator.',
  no_access: 'You signed in, but nobody gave this account access yet. Ask an administrator for it.',
  link_refused:
    'That GitHub account cannot be linked to your company identity. Ask an administrator for help.',
}

const notSetUp = (p: string) =>
  `Mitoshi and ${p} are not set up to work together. An administrator has to fix it.`

const reasonText: Record<string, (provider: string) => string> = {
  provider_unreachable: (p) =>
    `Mitoshi could not reach ${p}. Try again in a minute. If it goes on, tell an administrator.`,
  issuer_mismatch: notSetUp,
  client_refused: notSetUp,
  token_invalid: notSetUp,
  code_refused: () => 'The sign-in was not completed. Try again. If it goes on, tell an administrator.',
  nonce_mismatch: () => 'The answer belongs to another sign-in. Try again.',
  token_expired: (p) => `The clocks of Mitoshi and ${p} do not agree. An administrator has to fix it.`,
  auth_time_missing: (p) =>
    `Mitoshi needs to know when you signed in, and ${p} does not say it. An administrator has to turn it on.`,
  sign_in_too_old: (p) => `You signed in at ${p} too long ago. Sign out there, then sign in again.`,
  level_too_low: (p) => `This server asks for a stronger sign-in, such as a second factor at ${p}.`,
  provider_denied: (p) => `You have no access to Mitoshi at ${p}. Ask an administrator to give it to you.`,
  sign_in_expired: () => 'The sign-in took too long, or you came back in another browser. Try again.',
  github_refused: () => 'GitHub did not finish the sign-in. Try again.',
  account_blocked: () => 'This account was turned off. Ask an administrator.',
  session_not_stored: () => 'Mitoshi could not save your session. Try again in a minute.',
  github_account_taken: () =>
    'This GitHub account is already linked to another sign-in. Choose another account, or ask an administrator.',
  another_github_account: () =>
    'You are linked to another GitHub account. Choose that one, or ask an administrator.',
  github_account_pinned: () => 'An administrator named another GitHub account for you. Choose that one.',
}

const withReason = new Set(['login_failed', 'link_refused'])

/** Where the link with GitHub starts. After a refusal GitHub asks which account to use, or it would answer with the same one. */
export const linkAddress = (said: LoginSaid): string =>
  said.error ? '/auth/link?account=choose' : '/auth/link'

const requestId = /^[A-Za-z0-9_-]{1,64}$/

/** The text for what the server said and the id that finds the attempt in its log; null when nothing went wrong. */
export const loginProblem = (
  said: LoginSaid,
  providers: AuthProvider[],
): { text: string; request: string | null } | null => {
  if (!said.error) return null
  const name = providers.find((p) => p.id === said.provider)?.name ?? 'the provider'
  const because = withReason.has(said.error) ? own(reasonText, said.reason ?? '') : undefined
  return {
    text: because?.(name) ?? own(errorText, said.error) ?? 'Sign-in failed. Try again.',
    request: said.request && requestId.test(said.request) ? said.request : null,
  }
}

const CONTINUE = '/auth/logout/continue?'

/** Where the browser goes on to after a sign-out: the server's own address that leads to the provider, or null. */
export const readSignOut = (body: unknown): string | null => {
  const to = isPlainRecord(body) ? str(body['redirect']) : ''
  return to.startsWith(CONTINUE) ? to : null
}

/** True when the team server offers sign-in and this browser has no complete session yet. */
export const loginRequired = (c: AppConfig): boolean =>
  c.mode === 'server' && Array.isArray(c.providers) && c.providers.length > 0 && (!c.user || c.user === 'sso')
