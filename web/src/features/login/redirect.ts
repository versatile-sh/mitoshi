import { addressOf, place, rewrite } from '../../app/address'
import type { Mode } from '../../model/types'

const ASKED = 'mitoshi:asked'

/** The place to go to when an API call answered 401 in team mode, or null to stay where we are. */
export const loginTarget = (status: unknown, mode: Mode, at: string): string | null => {
  if (status !== 401 || mode !== 'server') return null
  return at.startsWith('/login') ? null : '/login'
}

/** Loads the login page after a 401 in team mode, so the app reads the session again. This tab keeps the page that was asked for. */
export const redirectToLogin = (status: unknown, mode: Mode): void => {
  const target = loginTarget(status, mode, place())
  if (!target) return
  sessionStorage.setItem(ASKED, addressOf(place()))
  location.assign(target)
}

/** Shows the page that was asked for before a sign-in, which always ends at home. */
export const returnToAsked = (): void => {
  const asked = place() === '/' ? sessionStorage.getItem(ASKED) : null
  if (asked === null) return
  sessionStorage.removeItem(ASKED)
  rewrite(asked)
}
