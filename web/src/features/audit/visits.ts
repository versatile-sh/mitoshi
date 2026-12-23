import { zoneOffset } from '../../lib/chart/chartKit'
import type { AuditEntry } from './derive'
import { readDetail } from './detail'

/** The same thing done again and again within minutes, as one row; a change is always a row of its own. */
export type Visit = { key: string; day: string; newest: AuditEntry; all: AuditEntry[] }

export type Day = { day: string; visits: Visit[] }

const PAUSE_MS = 10 * 60_000

const DAY_MS = 86_400_000

const often = /^(?:mcp|webhook|authz|ratelimit)\./

const wall = (ms: number, zone: string): number => ms + zoneOffset(ms, zone)

/** The date of an instant where the reader is, as `2026-12-18`. */
export const dayOf = (ms: number, zone: string): string => new Date(wall(ms, zone)).toISOString().slice(0, 10)

/** The instant at which a date begins where the reader is, moved by whole days. */
export const startOf = (date: string, zone: string, days = 0): string => {
  const utc = Date.parse(`${date}T00:00:00Z`) + days * DAY_MS
  const near = utc - zoneOffset(utc, zone)
  return new Date(utc - zoneOffset(near, zone)).toISOString()
}

const written = (day: string, over: Intl.DateTimeFormatOptions): string =>
  new Date(day).toLocaleDateString('en-GB', { ...over, timeZone: 'UTC' })

/** A date for a reader: today and yesterday by their names, the year only when it is another one. */
export const dayText = (day: string, today: string): string => {
  const back = Math.round((Date.parse(today) - Date.parse(day)) / DAY_MS)
  if (back === 0) return 'Today'
  if (back === 1) return 'Yesterday'
  const year = day.slice(0, 4)
  const date = `${written(day, { weekday: 'long' })} ${written(day, { day: 'numeric', month: 'long' })}`
  return year === today.slice(0, 4) ? date : `${date} ${year}`
}

const sameThing = (e: AuditEntry): string =>
  e.decision || often.test(e.action)
    ? [e.actor, e.action, e.target, e.decision, readDetail(e.detail).fields['rule']].join('\n')
    : ''

/** The events in their order, the newest first, with a thing that was done again within ten minutes on the row of its newest time. A row never holds more than one day. */
export const visitsOf = (entries: readonly AuditEntry[], zone: string): Visit[] => {
  const visits: Visit[] = []
  const going = new Map<string, Visit>()
  for (const e of entries) {
    const at = Date.parse(e.t)
    const day = dayOf(at, zone)
    const thing = sameThing(e)
    const id = `${day}\n${thing}`
    const visit = thing ? going.get(id) : undefined
    const before = visit?.all.at(-1)
    if (visit && before && Date.parse(before.t) - at <= PAUSE_MS) {
      visit.all.push(e)
      continue
    }
    const fresh = { key: `${e.tenant}-${e.seq}`, day, newest: e, all: [e] }
    going.set(id, fresh)
    visits.push(fresh)
  }
  return visits
}

/** The rows under the day they belong to. */
export const byDay = (visits: readonly Visit[]): Day[] => {
  const days: Day[] = []
  for (const v of visits) {
    const last = days.at(-1)
    if (last?.day === v.day) last.visits.push(v)
    else days.push({ day: v.day, visits: [v] })
  }
  return days
}
