import { flushSync } from 'react-dom'
import { prefersReducedMotion } from '../lib/motion'
import { preload } from './pages'
import { parseRoute, type Route } from './route'

type Transition = { finished: Promise<unknown> }
type TransitionDocument = Document & {
  startViewTransition?: (update: () => Promise<void>) => Transition
}

const MARK = 'data-vt'

let latest = 0
let crossfading = 0

const pageOf = (r: Route): string => {
  switch (r.name) {
    case 'run':
      return `run/${r.repo}/${r.id}/${r.attempt}`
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

const commit = (to: string): void => {
  const oldURL = location.href
  flushSync(() => {
    history.pushState(null, '', to)
    dispatchEvent(new HashChangeEvent('hashchange', { oldURL, newURL: location.href }))
  })
}

const markCrossfade = (): void => {
  crossfading += 1
  document.documentElement.setAttribute(MARK, '')
}

const releaseCrossfade = (): void => {
  crossfading = Math.max(0, crossfading - 1)
  if (crossfading === 0) document.documentElement.removeAttribute(MARK)
}

/** Goes to a hash route, cross-fading the content region when the page changes.
 * The page code loads first, so the swap mounts the page and never a placeholder. */
export const go = (to: string): void => {
  if (to === location.hash) return
  latest += 1
  const turn = latest
  const current = (): boolean => turn === latest
  const doc: TransitionDocument = document
  const next = parseRoute(to)
  if (pageOf(parseRoute(location.hash)) === pageOf(next)) {
    location.hash = to
    return
  }
  if (!doc.startViewTransition || prefersReducedMotion()) {
    const land = (): void => {
      if (current()) location.hash = to
    }
    void preload(next).then(land, land)
    return
  }
  markCrossfade()
  const transition = doc.startViewTransition(async () => {
    try {
      await preload(next)
    } catch {
      history.pushState(null, '', to)
      location.reload()
      return
    }
    if (current()) commit(to)
  })
  void transition.finished.then(releaseCrossfade, releaseCrossfade)
}
