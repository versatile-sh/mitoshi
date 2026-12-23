import type { GraphEdge } from './graph'
import type { Box, Plan } from './plan'

type End = 'failed' | 'timed out' | 'cancelled' | 'skipped'

type Ended = { box: Box; end: End }

const said: Record<End, readonly [one: string, many: string]> = {
  failed: ['failed', 'failed'],
  'timed out': ['timed out', 'timed out'],
  cancelled: ['was cancelled', 'were cancelled'],
  skipped: ['was skipped', 'were skipped'],
}

const conclusions: Record<End, string> = {
  failed: 'failure',
  'timed out': 'timed_out',
  cancelled: 'cancelled',
  skipped: 'skipped',
}

const legsThat = ({ legs }: Box, end: End): Box['legs'] =>
  legs.filter((l) => l.job.conclusion === conclusions[end])

const endOf = (box: Box): End | null => {
  for (const end of ['failed', 'timed out', 'cancelled'] as const)
    if (legsThat(box, end).length > 0) return end
  return legsThat(box, 'skipped').length === box.legs.length ? 'skipped' : null
}

const when = ({ box, end }: Ended): number =>
  Math.min(...legsThat(box, end).map((l) => Date.parse(l.job.completed_at ?? '') || Number.POSITIVE_INFINITY))

const byTime = (a: Ended, b: Ended): number => {
  const [x, y] = [when(a), when(b)]
  return x === y ? 0 : x - y
}

/** Of some boxes the first along the links, and for every box which of these come before it. */
const firstOf = (ended: readonly Ended[], links: readonly GraphEdge[]) => {
  const own = new Map(ended.map((e) => [e.box.id, e]))
  const into = new Map<string, string[]>()
  for (const l of links) into.set(l.to, [...(into.get(l.to) ?? []), l.from])
  const known = new Map<string, ReadonlySet<Ended>>()
  const before = (id: string): ReadonlySet<Ended> => {
    const done = known.get(id)
    if (done) return done
    const all = new Set<Ended>()
    known.set(id, all)
    for (const from of into.get(id) ?? []) {
      const earlier = before(from)
      const self = own.get(from)
      if (self && earlier.size === 0) all.add(self)
      for (const e of earlier) all.add(e)
    }
    return all
  }
  return {
    first: ended.filter((e) => before(e.box.id).size === 0).toSorted(byTime),
    before: (id: string): Ended[] => [...before(id)].toSorted(byTime),
  }
}

const listed = (names: readonly string[], most = 3): string => {
  const shown = names.length > most ? names.slice(0, most - 1) : names.slice(0, -1)
  const last = names.length > most ? `${names.length - shown.length} more` : (names.at(-1) ?? '')
  return shown.length > 0 ? `${shown.join(', ')} and ${last}` : last
}

const isSeveral = ({ box, end }: Ended): boolean => end !== 'skipped' && legsThat(box, end).length > 1

const nameOf = (ended: Ended): string => {
  const { box, end } = ended
  const [leg, ...more] = legsThat(box, end)
  if (!leg || box.legs.length === 1 || end === 'skipped') return box.name
  return isSeveral(ended) ? `${more.length + 1} ${box.name} jobs` : `${box.name} ${leg.name}`
}

const clausesOf = (ended: readonly Ended[]): string => {
  const clauses = [...new Set(ended.map((e) => e.end))].map((end) => {
    const same = ended.filter((e) => e.end === end)
    return `${listed(same.map(nameOf))} ${said[end][same.length > 1 || same.some(isSeveral) ? 1 : 0]}`
  })
  return clauses.some((c) => c.includes(' and ')) ? clauses.join(', ') : listed(clauses)
}

/** What went wrong in a run: the boxes where it began, each box that came after one of them and did not pass, what to say beside such a box, and all of it in one line. */
export type Faults = {
  first: ReadonlySet<string>
  after: ReadonlySet<string>
  reasons: ReadonlyMap<string, string>
  line: string
}

/** The reasons by job: each job of such a box that did not pass has that of its box. */
export const reasonsByJob = (boxes: readonly Box[], { reasons }: Faults): ReadonlyMap<number, string> =>
  new Map(
    boxes.flatMap(({ id, legs }) => {
      const reason = reasons.get(id)
      return reason
        ? legs.flatMap(({ job }) => (job.conclusion === 'success' ? [] : [[job.id, reason] as const]))
        : []
    }),
  )

const OWN_CONDITION = 'by its own condition'

/** Follows the links from what failed or was cancelled to what did not run or fails behind it. A skipped box gets its reason also in a run without a failure. */
export const faultsOf = ({ boxes, links }: Plan): Faults => {
  const ended = boxes.flatMap((box): Ended[] => {
    const end = endOf(box)
    return end ? [{ box, end }] : []
  })
  const wrong = firstOf(
    ended.filter((e) => e.end !== 'skipped'),
    links,
  )
  const skipped = firstOf(
    ended.filter((e) => e.end === 'skipped'),
    links,
  )
  const waits = new Set(links.map((l) => l.to))
  const isCut = ended.some((e) => e.end === 'cancelled')
  const reasonOf = ({ box, end }: Ended): string => {
    const causes = wrong.before(box.id)
    if (causes.length > 0) return `after ${clausesOf(causes)}`
    if (end !== 'skipped') return ''
    const earlier = skipped.before(box.id)
    if (earlier.length > 0) return `after ${clausesOf(earlier)}`
    return waits.has(box.id) && !isCut ? OWN_CONDITION : ''
  }
  const behind = ended.filter((e) => wrong.before(e.box.id).length > 0)
  const { first } = wrong
  return {
    first: new Set(first.map((e) => e.box.id)),
    after: new Set(behind.map((e) => e.box.id)),
    reasons: new Map(
      ended.flatMap((e) => {
        const reason = reasonOf(e)
        return reason ? [[e.box.id, reason] as const] : []
      }),
    ),
    line:
      first.length === 0
        ? ''
        : `${clausesOf(first)}.${behind.length > 0 ? ` After that, ${clausesOf(behind.toSorted(byTime))}.` : ''}`,
  }
}
