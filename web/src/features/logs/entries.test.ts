import { describe, expect, it } from 'vite-plus/test'
import { entriesOf } from './entries'
import type { LogLine } from './types'

const line = (t: string, text: string): LogLine => ({
  t,
  repo: 'o/r',
  workflow: 'ci',
  run_id: 7,
  attempt: 1,
  job: 'build',
  step: 'Run tests',
  level: 'error',
  text,
})

const early = line('2026-12-18T10:00:00Z', 'early')
const late = line('2026-12-18T11:00:00Z', 'late')

describe('entriesOf', () => {
  it('puts the newest line first', () => {
    expect(entriesOf([early, late]).map((e) => e.line)).toEqual([late, early])
  })

  it('keeps the name of a line when newer ones arrive above it', () => {
    const [before] = entriesOf([early])
    expect(entriesOf([late, early]).at(-1)?.id).toBe(before?.id)
  })

  it('tells two lines apart that say the same at the same moment', () => {
    const [one, two] = entriesOf([early, early])
    expect(one?.id).not.toBe(two?.id)
  })
})
