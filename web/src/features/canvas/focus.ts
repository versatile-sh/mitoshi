import { href, parseRoute, replaceHash } from '../../app/route'

export type Focus = { job?: number; step?: number; node?: string }

export type Groups = { open: string[]; shut: string[] }

export const focusOf = (hash: string): Focus => {
  const r = parseRoute(hash, '')
  if (r.name !== 'run') return {}
  if (r.job === undefined) return r.node ? { node: r.node } : {}
  return r.step === undefined ? { job: r.job } : { job: r.job, step: r.step }
}

export const groupsOf = (hash: string): Groups => {
  const r = parseRoute(hash, '')
  return r.name === 'run' ? { open: r.open ?? [], shut: r.shut ?? [] } : { open: [], shut: [] }
}

export const groupsHash = (hash: string, groups: Groups): string => {
  const r = parseRoute(hash, '')
  if (r.name !== 'run') return hash
  return href({
    name: 'run',
    repo: r.repo,
    id: r.id,
    attempt: r.attempt,
    ...(r.tab ? { tab: r.tab } : {}),
    ...(r.job ? { job: r.job } : {}),
    ...(r.step ? { step: r.step } : {}),
    ...(r.line ? { line: r.line } : {}),
    ...(r.pane ? { pane: r.pane } : {}),
    ...(r.node ? { node: r.node } : {}),
    ...(groups.open.length ? { open: groups.open } : {}),
    ...(groups.shut.length ? { shut: groups.shut } : {}),
  })
}

export const writeGroups = (groups: Groups): void => replaceHash(groupsHash(location.hash, groups))

export const focusHash = (hash: string, focus: Focus): string => {
  const r = parseRoute(hash, '')
  if (r.name !== 'run') return hash
  const selected =
    focus.job === undefined
      ? focus.node
        ? { node: focus.node }
        : {}
      : { job: focus.job, ...(focus.step === undefined ? {} : { step: focus.step }) }
  const groups = {
    ...(r.open ? { open: r.open } : {}),
    ...(r.shut ? { shut: r.shut } : {}),
  }
  return href({
    name: 'run',
    repo: r.repo,
    id: r.id,
    attempt: r.attempt,
    tab: 'pipeline',
    ...groups,
    ...selected,
  })
}

export const writeFocus = (focus: Focus, mode: 'push' | 'replace'): void => {
  const next = focusHash(location.hash, focus)
  if (next === location.hash) return
  if (mode === 'push') {
    location.hash = next
    return
  }
  replaceHash(next)
}
