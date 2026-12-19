import { isPlainRecord } from '../lib/record'
import { isFindingGroup, readFindings } from '../features/insights/types'

const lift = (v: unknown): unknown => {
  if (Array.isArray(v)) return v.map(lift)
  if (!isPlainRecord(v)) return v
  const own = Object.entries(v)
    .filter(([k]) => k !== 'untrusted')
    .map(([k, x]) => [k, lift(x)] as const)
  const text = isPlainRecord(v['untrusted']) ? Object.entries(v['untrusted']) : []
  const taken = new Set(own.map(([k]) => k))
  return Object.fromEntries([...own, ...text.filter(([k]) => !taken.has(k))])
}

const insights = (lifted: unknown): unknown => {
  if (!isPlainRecord(lifted) || !Array.isArray(lifted['groups']) || !lifted['groups'].every(isFindingGroup))
    return lifted
  return { ...lifted, groups: readFindings({ groups: lifted['groups'] }).groups }
}

/** Reshapes a tool payload to what the views read: the CI text a tool keeps under `untrusted` moves up one level, as text. */
export const normalizeResult = (kind: string, data: unknown): unknown => {
  const lifted = lift(data)
  return kind === 'insight' ? insights(lifted) : lifted
}
