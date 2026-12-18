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

const errorText: Record<string, string> = {
  login_failed: 'Sign-in did not finish. Try again, or pick another provider.',
  no_access: 'You signed in, but no access binding matches this account. Ask an administrator to add one.',
  link_refused: 'That GitHub account cannot be linked to this identity. Ask an administrator for help.',
}

/** The text for an error code the server put on the login URL; null for no code, a generic line for an unknown one. */
export const loginErrorText = (code: string | undefined): string | null => {
  if (!code) return null
  return own(errorText, code) ?? 'Sign-in failed. Try again.'
}

/** True when the team server offers sign-in and this browser has no complete session yet. */
export const loginRequired = (c: AppConfig): boolean =>
  c.mode === 'server' && Array.isArray(c.providers) && c.providers.length > 0 && (!c.user || c.user === 'sso')
