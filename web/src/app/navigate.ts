import { useDeferredValue } from 'react'
import { place } from './address'
import { codeOf } from './pages'
import { parseRoute, usePlace, type Route } from './route'
import { loadVersion, versionStore } from './version'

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
      return r.test ? `e2e/${r.repo ?? ''}/${r.test}` : 'e2e'
    case 'pick':
      return r.tab
    default:
      return r.name
  }
}

/** The address the page tree draws. It follows the live one in the background, so the menu answers a click at once. */
export const usePageAddress = (): string => useDeferredValue(usePlace())

/** Goes to a hash route, at once when its code is here; else the code of the page or the tab loads first, with the one on screen still in use, so nothing opens as a placeholder. */
export const go = (to: string): void => {
  if (to === place()) return
  latest += 1
  const turn = latest
  const next = parseRoute(to)
  const newer = pageOf(parseRoute(place())) === pageOf(next) ? null : versionStore.get()
  if (newer !== null) {
    loadVersion(newer, to)
    return
  }
  const missing = codeOf(next).filter((p) => !p.isWarm())
  if (missing.length === 0) {
    location.hash = to
    return
  }
  const land = (): void => {
    if (turn === latest) location.hash = to
  }
  const reload = (): void => {
    if (turn !== latest) return
    history.pushState(null, '', to)
    location.reload()
  }
  void Promise.all(missing.map((p) => p.warm())).then(land, reload)
}
