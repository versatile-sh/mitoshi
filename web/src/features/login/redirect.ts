import { place } from '../../app/address'
import type { Mode } from '../../model/types'
/** The place to go to when an API call answered 401 in team mode, or null to stay where we are. */
export const loginTarget = (status: unknown, mode: Mode, at: string): string | null => {
  if (status !== 401 || mode !== 'server') return null
  return at.startsWith('/login') ? null : '/login'
}

/** Loads the login page after a 401 in team mode, so the app reads the session again. */
export const redirectToLogin = (status: unknown, mode: Mode): void => {
  const target = loginTarget(status, mode, place())
  if (target) location.assign(target)
}
