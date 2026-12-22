import { useDeferredValue } from 'react'
import { flushSync } from 'react-dom'
import { prefersReducedMotion } from '../lib/motion'
import { preload } from './pages'
import { parseRoute, useHash, type Route } from './route'

type Transition = { finished: Promise<unknown> }
type TransitionDocument = Document & {
  startViewTransition?: (update: () => void) => Transition
}

const MARK = 'data-vt'

let latest = 0
let crossfading = 0
let swapped = ''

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

const depthOf = (r: Route): number => {
  switch (r.name) {
    case 'run':
      return r.tests?.replay ? 3 : 2
    case 'pr':
      return 2
    case 'repo':
      return 1
    case 'e2e':
      return r.test ? 2 : r.repo ? 1 : 0
    default:
      return 'repo' in r && r.repo ? 1 : 0
  }
}

/** Which way the reader goes: `in` to a part of what is shown, `out` to what holds it, `over` to a page beside it. */
export const wayTo = (from: Route, to: Route): 'in' | 'out' | 'over' => {
  const by = depthOf(to) - depthOf(from)
  return by > 0 ? 'in' : by < 0 ? 'out' : 'over'
}

/** The address the page tree draws. It follows the live one in the background, so the menu answers a click at once, and takes it without delay where `go` swaps two pages inside a transition. */
export const usePageAddress = (): string => {
  const live = useHash()
  const behind = useDeferredValue(live)
  return live === swapped ? live : behind
}

const landed = (): void => {
  for (const a of document.getElementById('content')?.getAnimations({ subtree: true }) ?? []) {
    const end = a.effect?.getComputedTiming().endTime
    if (a instanceof CSSAnimation && typeof end === 'number' && Number.isFinite(end)) a.finish()
  }
}

const commit = (to: string): void => {
  const oldURL = location.href
  history.pushState(null, '', to)
  swapped = location.hash
  flushSync(() => {
    dispatchEvent(new HashChangeEvent('hashchange', { oldURL, newURL: location.href }))
  })
  landed()
}

const markCrossfade = (way: string): void => {
  crossfading += 1
  document.documentElement.setAttribute(MARK, way)
}

const releaseCrossfade = (): void => {
  crossfading = Math.max(0, crossfading - 1)
  if (crossfading === 0) document.documentElement.removeAttribute(MARK)
}

/** Goes to a hash route, cross-fading the content region toward where the reader goes when the page changes.
 * The page code loads first, with the page on screen still in use, so the swap mounts the page and never a placeholder; the new page is whole in its first frame, because only the page as a whole moves. */
export const go = (to: string): void => {
  if (to === location.hash) return
  latest += 1
  const turn = latest
  const current = (): boolean => turn === latest
  const doc: TransitionDocument = document
  const from = parseRoute(location.hash)
  const next = parseRoute(to)
  if (pageOf(from) === pageOf(next)) {
    location.hash = to
    return
  }
  const land = (): void => {
    if (!current()) return
    if (!doc.startViewTransition || prefersReducedMotion()) {
      location.hash = to
      return
    }
    markCrossfade(wayTo(from, next))
    const transition = doc.startViewTransition(() => {
      if (current()) commit(to)
    })
    void transition.finished.then(releaseCrossfade, releaseCrossfade)
  }
  const reload = (): void => {
    if (!current()) return
    history.pushState(null, '', to)
    location.reload()
  }
  void preload(next).then(land, reload)
}
