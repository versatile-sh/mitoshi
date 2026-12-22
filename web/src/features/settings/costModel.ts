import { asRecord, list, num, str, type Json } from '../../model/read'

export type CostRate = { multiplier: number; rateMicros: number }

export type CostPrices = { currency: string; classes: Record<string, CostRate>; selfHostedRateMicros: number }

export type CostVersion = { version: number; digest: string; actor: string; createdAt: string }

export type CostDoc = {
  version: number
  digest: string
  persisted: boolean
  microsPerUnit: number
  prices: CostPrices
  defaults: CostPrices
  defaultsAsOf: string
  defaultsSource: string
  versions: CostVersion[]
}

const pricesOf = (v: Json): CostPrices => {
  const classes: Record<string, CostRate> = {}
  for (const [k, r] of Object.entries(asRecord(v['classes'])))
    classes[k] = { multiplier: num(asRecord(r)['multiplier']), rateMicros: num(asRecord(r)['rate_micros']) }
  return {
    currency: str(v['currency']) || 'USD',
    classes,
    selfHostedRateMicros: num(v['self_hosted_rate_micros']),
  }
}

/** Reads the price table document of `GET /api/settings/cost`; null when the server does not offer it. */
export const readCostDoc = (body: unknown): CostDoc | null => {
  const v = asRecord(body)
  if (Object.keys(v).length === 0) return null
  return {
    version: num(v['version']),
    digest: str(v['digest']),
    persisted: v['persisted'] === true,
    microsPerUnit: num(v['micros_per_unit'], 1_000_000),
    prices: pricesOf(asRecord(v['prices'])),
    defaults: pricesOf(asRecord(v['defaults'])),
    defaultsAsOf: str(v['defaults_as_of']),
    defaultsSource: str(v['defaults_source']),
    versions: list(v['versions']).map((r) => ({
      version: num(r['version']),
      digest: str(r['digest']),
      actor: str(r['actor']),
      createdAt: str(r['created_at']),
    })),
  }
}

const MICROS = 1_000_000

/** Micro-units as a dollar amount without trailing zeros, using integers only. */
export const dollarsOf = (micros: number): string => {
  const whole = Math.trunc(micros / MICROS)
  const frac = String(micros % MICROS)
    .padStart(6, '0')
    .replace(/0+$/, '')
  return frac === '' ? String(whole) : `${whole}.${frac}`
}

/** A dollar amount typed by a person as micro-units, or null when it is not a non-negative amount with at most six decimals. */
export const microsOf = (text: string): number | null => {
  const m = /^(\d{1,6})(?:\.(\d{0,6}))?$/.exec(text.trim())
  if (!m) return null
  return Number(m[1]) * MICROS + Number((m[2] ?? '').padEnd(6, '0'))
}

export type CostDraft = { classes: Record<string, { multiplier: string; rate: string }>; self: string }

export const draftOf = (p: CostPrices): CostDraft => ({
  classes: Object.fromEntries(
    Object.entries(p.classes).map(([k, r]) => [
      k,
      { multiplier: String(r.multiplier), rate: dollarsOf(r.rateMicros) },
    ]),
  ),
  self: dollarsOf(p.selfHostedRateMicros),
})

export type CostPut = {
  version: number
  prices: {
    currency: string
    classes: Record<string, { multiplier: number; rate_micros: number }>
    self_hosted_rate_micros: number
  }
}

export type Built =
  | { put: CostPut; errors: Record<string, string> }
  | { put: null; errors: Record<string, string> }

/** Turns a draft into the update body, or the error of each field that is not a valid number. */
export const toPut = (version: number, currency: string, d: CostDraft): Built => {
  const errors: Record<string, string> = {}
  const classes: CostPut['prices']['classes'] = {}
  for (const [k, r] of Object.entries(d.classes)) {
    const multiplier = /^\d{1,3}$/.test(r.multiplier.trim()) ? Number(r.multiplier) : null
    const rate = microsOf(r.rate)
    if (multiplier === null || multiplier < 1 || multiplier > 100)
      errors[`${k}.multiplier`] = 'A whole number from 1 to 100.'
    if (rate === null || rate > 10 * MICROS)
      errors[`${k}.rate`] = 'Dollars per minute, up to 6 decimals and at most 10.'
    if (multiplier !== null && rate !== null && !errors[`${k}.multiplier`] && !errors[`${k}.rate`])
      classes[k] = { multiplier, rate_micros: rate }
  }
  const self = microsOf(d.self)
  if (self === null || self > 10 * MICROS)
    errors['self'] = 'Dollars per minute, up to 6 decimals and at most 10.'
  if (Object.keys(errors).length > 0 || self === null) return { put: null, errors }
  return { put: { version, prices: { currency, classes, self_hosted_rate_micros: self } }, errors }
}

/** How many rows of the draft differ from the saved prices, the self-hosted one included. */
export const changedPrices = (saved: CostPrices, d: CostDraft): number => {
  const base = draftOf(saved)
  const keys = new Set([...Object.keys(base.classes), ...Object.keys(d.classes)])
  const rows = [...keys].filter((k) => {
    const a = base.classes[k]
    const b = d.classes[k]
    return (
      a === undefined || b === undefined || a.multiplier !== b.multiplier.trim() || a.rate !== b.rate.trim()
    )
  }).length
  return rows + (base.self === d.self.trim() ? 0 : 1)
}

/** True when a 409 says the table changed since it was loaded. */
export const isStale = (status: number, detail: string): boolean =>
  status === 409 && /changed since/i.test(detail)
