import { useDeferredValue } from 'react'
import { preload } from './pages'
import { parseRoute, useHash, type Route } from './route'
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
export const usePageAddress = (): string => useDeferredValue(useHash())

/** Goes to a hash route. The code of another page loads first, with the page on screen still in use, so the next one never opens as a placeholder. */
export const go = (to: string): void => {
  if (to === location.hash) return
  latest += 1
  const turn = latest
  const next = parseRoute(to)
  if (pageOf(parseRoute(location.hash)) === pageOf(next)) {
    location.hash = to
    return
  }
  const newer = versionStore.get()
  if (newer !== null) {
    loadVersion(newer, to)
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
  void preload(next).then(land, reload)
}
