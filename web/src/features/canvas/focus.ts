import { href, parseRoute } from '../../app/route'

export type Focus = { job?: number; step?: number }

export const focusOf = (hash: string): Focus => {
  const r = parseRoute(hash, '')
  if (r.name !== 'run' || r.job === undefined) return {}
  return r.step === undefined ? { job: r.job } : { job: r.job, step: r.step }
}

export const focusHash = (hash: string, focus: Focus): string => {
  const r = parseRoute(hash, '')
  if (r.name !== 'run') return hash
  const selected =
    focus.job === undefined
      ? {}
      : { job: focus.job, ...(focus.step === undefined ? {} : { step: focus.step }) }
  return href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt, tab: 'pipeline', ...selected })
}

export const writeFocus = (focus: Focus, mode: 'push' | 'replace'): void => {
  const next = focusHash(location.hash, focus)
  if (next === location.hash) return
  if (mode === 'push') {
    location.hash = next
    return
  }
  const oldURL = location.href
  history.replaceState(history.state, '', `${location.pathname}${location.search}${next}`)
  dispatchEvent(new HashChangeEvent('hashchange', { oldURL, newURL: location.href }))
}
