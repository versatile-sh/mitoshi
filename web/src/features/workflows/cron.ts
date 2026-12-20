const FIELD_RANGES: readonly (readonly [number, number])[] = [
  [0, 59],
  [0, 23],
  [1, 31],
  [1, 12],
  [0, 6],
]

const MONTHS = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec']
const DAYS = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat']

const word = (v: string, names: readonly string[], offset: number): number => {
  const at = names.indexOf(v.toLowerCase())
  return at >= 0 ? at + offset : Number(v)
}

const fieldValues = (field: string, index: number): Set<number> | null => {
  const range = FIELD_RANGES[index]
  if (!range) return null
  const [lo, hi] = range
  const names = index === 3 ? MONTHS : index === 4 ? DAYS : []
  const offset = index === 3 ? 1 : 0
  const out = new Set<number>()
  for (const part of field.split(',')) {
    const [span = '', stepText] = part.split('/')
    const step = stepText === undefined ? 1 : Number(stepText)
    if (!Number.isInteger(step) || step < 1) return null
    let from = lo
    let to = hi
    if (span !== '*') {
      const [a = '', b] = span.split('-')
      from = word(a, names, offset)
      to = b === undefined ? (stepText === undefined ? from : hi) : word(b, names, offset)
    }
    if (!Number.isInteger(from) || !Number.isInteger(to)) return null
    if (index === 4) {
      if (from === 7) from = 0
      if (to === 7 && from !== 0) to = 6
    }
    if (from < lo || to > hi || from > to) return null
    for (let v = from; v <= to; v += step) out.add(v)
  }
  return out
}

type Schedule = { minutes: number[]; hours: number[]; days: Set<number>; months: Set<number>; weekdays: Set<number>; anyDay: boolean; anyWeekday: boolean }

const compile = (cron: string): Schedule | null => {
  const fields = cron.trim().split(/\s+/)
  if (fields.length !== 5) return null
  const sets = fields.map((f, i) => fieldValues(f, i))
  const [minutes, hours, days, months, weekdays] = sets
  if (!minutes || !hours || !days || !months || !weekdays) return null
  return {
    minutes: [...minutes].toSorted((a, b) => a - b),
    hours: [...hours].toSorted((a, b) => a - b),
    days,
    months,
    weekdays,
    anyDay: fields[2] === '*',
    anyWeekday: fields[4] === '*',
  }
}

const dayMatches = (s: Schedule, d: Date): boolean => {
  const inMonth = s.days.has(d.getUTCDate())
  const inWeek = s.weekdays.has(d.getUTCDay())
  if (s.anyDay && s.anyWeekday) return true
  if (s.anyDay) return inWeek
  if (s.anyWeekday) return inMonth
  return inMonth || inWeek
}

const HORIZON_DAYS = 800

/** The first time after `from` that a five-field cron fires; GitHub reads schedules in UTC, so the instant is returned and the caller shows it in local time. Null for an invalid cron or one that never fires. */
export const nextRun = (cron: string, from: Date): Date | null => {
  const s = compile(cron)
  if (!s) return null
  const day = new Date(Date.UTC(from.getUTCFullYear(), from.getUTCMonth(), from.getUTCDate()))
  for (let i = 0; i <= HORIZON_DAYS; i++, day.setUTCDate(day.getUTCDate() + 1)) {
    if (!s.months.has(day.getUTCMonth() + 1) || !dayMatches(s, day)) continue
    for (const h of s.hours)
      for (const m of s.minutes) {
        const at = new Date(Date.UTC(day.getUTCFullYear(), day.getUTCMonth(), day.getUTCDate(), h, m))
        if (at.getTime() > from.getTime()) return at
      }
  }
  return null
}

/** The earliest next firing of several crons. */
export const nextOf = (crons: string[], from: Date): Date | null =>
  crons
    .map((c) => nextRun(c, from))
    .reduce<Date | null>((best, at) => (at && (!best || at < best) ? at : best), null)
