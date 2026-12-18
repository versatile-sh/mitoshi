import { flushSync } from 'react-dom'
import { prefersReducedMotion } from '../lib/motion'
import { preload } from './pages'
import { parseRoute, type Route } from './route'

type Transition = { finished: Promise<unknown> }
type TransitionDocument = Document & {
  startViewTransition?: (update: () => Promise<void>) => Transition
}

const MARK = 'data-vt'

const pageOf = (r: Route): string => {
  switch (r.name) {
    case 'run':
      return `run/${r.repo}/${r.id}/${r.attempt}`
    case 'pr':
      return `pr/${r.repo}/${r.number}`
    case 'repo':
      return `repo/${r.repo}`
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

/** Absolute address of a hash route, for a new tab. */
export const addressOf = (to: string): string =>
  `${location.origin}${location.pathname}${location.search}${to}`

export const openInTab = (to: string): void => {
  window.open(addressOf(to), '_blank', 'noopener')
}

/** Goes to a hash route: a cross-fade of the content region when the page changes, a plain change otherwise. */
export const go = (to: string): void => {
  if (to === location.hash) return
  const doc: TransitionDocument = document
  const next = parseRoute(to, '')
  const same = pageOf(parseRoute(location.hash, '')) === pageOf(next)
  if (!doc.startViewTransition || same || prefersReducedMotion()) {
    location.hash = to
    return
  }
  const root = document.documentElement
  root.setAttribute(MARK, '')
  const clear = () => root.removeAttribute(MARK)
  const transition = doc.startViewTransition(async () => {
    try {
      await preload(next)
    } catch {
      history.pushState(null, '', to)
      location.reload()
      return
    }
    commit(to)
  })
  void transition.finished.then(clear, clear)
}
