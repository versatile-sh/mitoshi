import { describe, expect, it } from 'vite-plus/test'
import {
  DEFAULT_RANGE,
  SAMPLE_RANGE,
  fieldOf,
  inTimeRange,
  instantOf,
  isRange,
  readTimeRange,
  timeLabel,
  timeQuery,
  writeTimeRange,
} from './range'

describe('readTimeRange', () => {
  it('reads a preset from the query', () => {
    expect(readTimeRange('?range=7d')).toEqual({ kind: 'preset', preset: '7d' })
    expect(readTimeRange('?demo&range=1h')).toEqual({ kind: 'preset', preset: '1h' })
  })
  it('falls back to the default for a missing or unknown preset', () => {
    expect(readTimeRange('')).toEqual({ kind: 'preset', preset: DEFAULT_RANGE })
    expect(readTimeRange('?range=2y')).toEqual({ kind: 'preset', preset: DEFAULT_RANGE })
  })
  it('names the two weeks of the sample until another range is picked', () => {
    expect(readTimeRange('?demo')).toEqual({ kind: 'preset', preset: SAMPLE_RANGE })
    expect(readTimeRange('?demo&range=24h')).toEqual({ kind: 'preset', preset: '24h' })
  })
  it('reads a custom window and rejects a broken one', () => {
    const from = '2026-12-18T08:00:00.000Z'
    const to = '2026-12-18T10:00:00.000Z'
    expect(readTimeRange(`?range=custom&from=${from}&to=${to}`)).toEqual({ kind: 'custom', from, to })
    expect(readTimeRange(`?range=custom&from=${to}&to=${from}`)).toEqual({
      kind: 'preset',
      preset: DEFAULT_RANGE,
    })
    expect(readTimeRange('?range=custom&from=x&to=y')).toEqual({ kind: 'preset', preset: DEFAULT_RANGE })
  })
})

describe('writeTimeRange', () => {
  it('writes a preset and keeps the other parameters', () => {
    const q = new URLSearchParams('?demo')
    writeTimeRange(q, { kind: 'preset', preset: '7d' })
    expect(q.get('range')).toBe('7d')
    expect(q.has('demo')).toBe(true)
  })
  it('writes the default preset too, so a shared url means the same range for every reader', () => {
    const q = new URLSearchParams('?range=7d&from=a&to=b')
    writeTimeRange(q, { kind: 'preset', preset: DEFAULT_RANGE })
    expect(q.toString()).toBe(`range=${DEFAULT_RANGE}`)
  })
  it('writes a custom window', () => {
    const q = new URLSearchParams()
    writeTimeRange(q, { kind: 'custom', from: '2026-12-18T08:00:00.000Z', to: '2026-12-18T10:00:00.000Z' })
    expect(q.get('range')).toBe('custom')
    expect(q.get('from')).toBe('2026-12-18T08:00:00.000Z')
  })
})

describe('timeQuery', () => {
  it('passes the preset token as since', () => {
    expect(timeQuery({ kind: 'preset', preset: '6h' })).toEqual({ since: '6h' })
  })
  it('passes a custom window as since and until', () => {
    expect(timeQuery({ kind: 'custom', from: 'a', to: 'b' })).toEqual({ since: 'a', until: 'b' })
  })
})

describe('timeLabel and isRange', () => {
  it('names a preset', () => {
    expect(timeLabel({ kind: 'preset', preset: '24h' })).toBe('Last 24 hours')
  })
  it('accepts the six presets only', () => {
    expect(['1h', '6h', '24h', '7d', '14d', '30d'].every(isRange)).toBe(true)
    expect(isRange('1y')).toBe(false)
  })
})

describe('inTimeRange', () => {
  const now = Date.parse('2026-12-18T12:00:00Z')
  it('keeps a timestamp inside a preset window and drops an older one', () => {
    expect(inTimeRange('2026-12-18T11:30:00Z', { kind: 'preset', preset: '1h' }, now)).toBe(true)
    expect(inTimeRange('2026-12-18T10:30:00Z', { kind: 'preset', preset: '1h' }, now)).toBe(false)
  })
  it('keeps a timestamp inside a custom window only', () => {
    const t = { kind: 'custom', from: '2026-12-18T08:00:00Z', to: '2026-12-18T10:00:00Z' } as const
    expect(inTimeRange('2026-12-18T09:00:00Z', t, now)).toBe(true)
    expect(inTimeRange('2026-12-18T11:00:00Z', t, now)).toBe(false)
  })
})

describe('the dates of a custom range', () => {
  const at = Date.parse('2026-12-18T14:05:00.000Z')

  it('stand in the fields by the clock of the chosen time zone, and are read back by the same one', () => {
    const fields = {
      UTC: '2026-12-18T14:05',
      'America/Sao_Paulo': '2026-12-18T11:05',
      'Asia/Tokyo': '2026-12-18T23:05',
    }
    for (const [zone, field] of Object.entries(fields)) {
      expect(fieldOf(at, zone)).toBe(field)
      expect(instantOf(field, zone)).toBe(at)
    }
    expect(instantOf(fieldOf(at, 'local'), 'local')).toBe(at)
  })

  it('keep the hour on both sides of a change of the clock', () => {
    expect(instantOf('2026-10-24T09:00', 'Europe/Berlin')).toBe(Date.parse('2026-10-24T07:00:00Z'))
    expect(instantOf('2026-10-26T09:00', 'Europe/Berlin')).toBe(Date.parse('2026-10-26T08:00:00Z'))
  })

  it('name no instant while a field is empty', () => {
    expect(instantOf('', 'UTC')).toBeNaN()
    expect(instantOf('', 'local')).toBeNaN()
  })
})
