import { plural } from '../../lib/format'
import { ms } from '../e2e/derive'
import { isBad } from './model'
import type { Line, Replay, Request, Step } from './types'

const SLOWER_BY_MS = 500
const SLOWER_TIMES = 2
const MOST = 200

export type DifferenceKind = 'result' | 'here' | 'there' | 'time' | 'request' | 'console'

/** One thing that went another way in the other attempt, at a step and a moment of the attempt on screen. */
export type Difference = { kind: DifferenceKind; step: number; at: number; text: string; detail: string }

type Ids = Map<string, number>

const plain = (text: string): string => text.replace(/\d+/g, '#')

const keysOf = (steps: readonly Step[], ids: Ids): number[] => {
  const keys: number[] = []
  for (const s of steps) {
    const key = [keys[s.parent - 1] ?? 0, s.kind, plain(s.name), plain(s.target)].join('\n')
    const id = ids.get(key) ?? ids.size + 1
    ids.set(key, id)
    keys.push(id)
  }
  return keys
}

/** For each step of one attempt, the number of the same step in another, 0 for none: the same name and target in the same groups, in the same order. Numbers inside a name may differ. */
export const pairSteps = (here: readonly Step[], there: readonly Step[]): number[] => {
  const ids: Ids = new Map()
  const open = new Map<number, number[]>()
  keysOf(there, ids).forEach((key, i) => {
    const same = open.get(key)
    if (same) same.push(i + 1)
    else open.set(key, [i + 1])
  })
  const used = new Map<number, number>()
  return keysOf(here, ids).map((key) => {
    const nth = used.get(key) ?? 0
    used.set(key, nth + 1)
    return open.get(key)?.[nth] ?? 0
  })
}

export const stepText = (s: Pick<Step, 'name' | 'target'>): string =>
  [s.name, s.target].filter(Boolean).join(' ')

const took = (s: Step): number => s.end_ms - s.start_ms

const results = (a: Replay, b: Replay, pair: readonly number[], name: string): Difference[] => {
  const told = new Set<number>()
  const found: Difference[] = []
  for (let i = a.steps.length - 1; i >= 0; i -= 1) {
    const s = a.steps[i]
    const other = b.steps[(pair[i] ?? 0) - 1]
    if (!s || !other || (s.error === '') === (other.error === '')) continue
    if (!told.has(i + 1))
      found.push({
        kind: 'result',
        step: i + 1,
        at: s.end_ms,
        text: stepText(s),
        detail: s.error ? `Failed here, passed in ${name}` : `Passed here, failed in ${name}`,
      })
    told.add(s.parent)
  }
  return found
}

type Absent = { among: number[]; after: number[] }

const absentOf = (steps: readonly Step[], pair: readonly number[]): Absent => {
  const last = pair.findLastIndex((n) => n !== 0)
  const alone = steps.flatMap((s, i) =>
    pair[i] === 0 && (s.parent === 0 || pair[s.parent - 1] !== 0) ? [i + 1] : [],
  )
  const after = alone.filter((n) => n > last + 1)
  return after.length > 1 ? { among: alone.filter((n) => n <= last), after } : { among: alone, after: [] }
}

const onlyHere = (a: Replay, pair: readonly number[], name: string): Difference[] => {
  const { among, after } = absentOf(a.steps, pair)
  const row = (step: number, text: string, detail: string): Difference => ({
    kind: 'here',
    step,
    at: a.steps[step - 1]?.start_ms ?? 0,
    text,
    detail,
  })
  return [
    ...among.flatMap((n) => {
      const s = a.steps[n - 1]
      return s ? [row(n, stepText(s), `Not in ${name}`)] : []
    }),
    ...after
      .slice(0, 1)
      .map((n) => row(n, plural(after.length, 'more step'), `Not in ${name}, which ended before`)),
  ]
}

const onlyThere = (a: Replay, b: Replay, back: readonly number[], name: string): Difference[] => {
  const { among, after } = absentOf(b.steps, back)
  const rows = among.flatMap((n): Difference[] => {
    const s = b.steps[n - 1]
    const near = back.slice(0, n).findLast((x) => x !== 0) ?? 1
    return s
      ? [
          {
            kind: 'there',
            step: near,
            at: a.steps[near - 1]?.start_ms ?? 0,
            text: stepText(s),
            detail: `Only in ${name}`,
          },
        ]
      : []
  })
  if (after.length === 0) return rows
  return [
    ...rows,
    {
      kind: 'there',
      step: a.steps.length,
      at: a.duration_ms,
      text: plural(after.length, 'more step'),
      detail: `Only in ${name}, after the last step here`,
    },
  ]
}

const times = (a: Replay, b: Replay, pair: readonly number[], name: string): Difference[] =>
  a.steps.flatMap((s, i) => {
    const other = b.steps[(pair[i] ?? 0) - 1]
    if (!other || (s.kind !== 'action' && s.kind !== 'assert') || s.open || other.open) return []
    if ((s.error === '') !== (other.error === '')) return []
    const [more, less] = [Math.max(took(s), took(other)), Math.min(took(s), took(other))]
    if (more - less < SLOWER_BY_MS || more < less * SLOWER_TIMES) return []
    return [
      {
        kind: 'time' as const,
        step: i + 1,
        at: s.start_ms,
        text: stepText(s),
        detail: `${ms(took(s))} here, ${ms(took(other))} in ${name}`,
      },
    ]
  })

const answer = (r: Request): string => r.failure || (r.status ? String(r.status) : 'no answer')

const requestKey = (r: Request): string => `${r.method} ${plain(r.url)}`

const answersOf = (requests: readonly Request[]): Map<string, Set<string>> => {
  const all = new Map<string, Set<string>>()
  for (const r of requests) {
    const key = requestKey(r)
    const known = all.get(key)
    if (known) known.add(answer(r))
    else all.set(key, new Set([answer(r)]))
  }
  return all
}

const requests = (a: Replay, b: Replay, stepOf: (at: number) => number, name: string): Difference[] => {
  const there = answersOf(b.requests)
  const told = new Set<string>()
  return a.requests.flatMap((r) => {
    const known = there.get(requestKey(r))
    const said = answer(r)
    const once = `${requestKey(r)} ${said}`
    if (!known || known.has(said) || told.has(once)) return []
    told.add(once)
    return [
      {
        kind: 'request' as const,
        step: stepOf(r.at_ms),
        at: r.at_ms,
        text: `${r.method} ${r.url}`,
        detail: `${said} here, ${[...known].join(' and ')} in ${name}`,
      },
    ]
  })
}

const isError = (l: Line): boolean => l.level === 'error'

const messages = (a: Replay, b: Replay, stepOf: (at: number) => number, name: string): Difference[] => {
  const told = new Set(b.console.filter(isError).map((l) => plain(l.text)))
  return a.console.flatMap((l) => {
    const text = plain(l.text)
    if (!isError(l) || told.has(text)) return []
    told.add(text)
    return [
      {
        kind: 'console' as const,
        step: stepOf(l.at_ms),
        at: l.at_ms,
        text: l.text,
        detail: `Not in ${name}`,
      },
    ]
  })
}

/** What went another way in the attempt called `name`, in the order of the attempt on screen: results, steps, times, answers and errors of the console. */
export const differencesOf = (
  here: Replay,
  there: Replay,
  stepOf: (at: number) => number,
  name: string,
): Difference[] => {
  const pair = pairSteps(here.steps, there.steps)
  const back = pairSteps(there.steps, here.steps)
  return [
    ...results(here, there, pair, name),
    ...onlyHere(here, pair, name),
    ...onlyThere(here, there, back, name),
    ...times(here, there, pair, name),
    ...requests(here, there, stepOf, name),
    ...messages(here, there, stepOf, name),
  ]
    .toSorted((x, y) => x.at - y.at || x.step - y.step)
    .slice(0, MOST)
}

/** How many requests of a replay broke or were refused. */
export const badRequests = (r: Pick<Replay, 'requests'>): number => r.requests.filter(isBad).length

/** How many errors the console of a replay holds. */
export const consoleErrors = (r: Pick<Replay, 'console'>): number => r.console.filter(isError).length
