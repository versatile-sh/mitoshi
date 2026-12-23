import { place } from '../../app/address'
import type { Mode } from '../../model/types'
/** The hash to go to when an API call answered 401 in team mode, or null to stay where we are. */
export const loginTarget = (status: unknown, mode: Mode, hash: string): string | null => {
  if (status !== 401 || mode !== 'server') return null
  return hash.startsWith('/login') ? null : '/login'
}

/** Sends the browser to the login page after a 401 in team mode and reloads it so the page reads the session again. */
export const redirectToLogin = (status: unknown, mode: Mode): void => {
  const target = loginTarget(status, mode, place())
  if (!target) return
  location.hash = target
  location.reload()
}
