import { useDeferredValue } from 'react'
import { lostStore } from '../lib/bring'
import { addressOf, isHere, place, push } from './address'
import { codeOf } from './pages'
import { parseRoute, usePlace, type Route } from './route'
import { loadAgain, loadVersion, versionStore } from './version'

let latest = 0

const pageOf = (r: Route): string => {
  switch (r.name) {
    case 'run':
      return `run/${r.repo}/${r.id}/${r.attempt}${r.tests?.replay ? '/replay' : ''}`
    case 'pr':
      return `pr/${r.repo}/${r.number}`
    case 'repo':
      return `repo/${r.repo}`
    case 'e2e':
      return 'test' in r ? `e2e/${r.repo}/${r.test}` : 'e2e'
    case 'pick':
      return r.tab
    default:
      return r.name
  }
}

/** The place the page tree draws. It follows the live one in the background, so the menu answers a click at once. */
export const usePageAddress = (): string => useDeferredValue(usePlace())

/** Goes to a place of the app, at once when its code is here; else the code of the page or the tab loads first, with the one on screen still in use, so nothing opens as a placeholder.
 * Another page loads anew when there is a newer version, or when a piece of this one was lost on its way. */
export const go = (to: string): void => {
  if (isHere(to)) return
  latest += 1
  const turn = latest
  const next = parseRoute(to)
  const leaves = pageOf(parseRoute(place())) !== pageOf(next)
  const newer = versionStore.get()
  if (leaves && newer !== null) {
    loadVersion(newer, to)
    return
  }
  if (leaves && lostStore.get() !== null && navigator.onLine) {
    loadAgain(to)
    return
  }
  const missing = codeOf(next).filter((p) => !p.isWarm())
  if (missing.length === 0) {
    push(to)
    return
  }
  const land = (): void => {
    if (turn === latest) push(to)
  }
  const reload = (): void => {
    if (turn === latest) location.assign(addressOf(to))
  }
  void Promise.all(missing.map((p) => p.warm())).then(land, reload)
}
