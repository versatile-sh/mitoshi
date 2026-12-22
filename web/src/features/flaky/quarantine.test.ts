import { describe, expect, it } from 'vite-plus/test'
import { dayText, quarantineText } from './quarantine'
import { readQuarantine } from './types'

const entry = {
  repo: 'o/r',
  suite: 'pkg/net',
  name: 'TestRetry',
  stack: 'go',
  reason: 'The clock is real',
  actor: 'ana',
  at: '2026-11-28T10:00:00Z',
  until: '2027-01-15T00:00:00Z',
}

describe('a quarantine', () => {
  it('names the day it was given, wherever the reader is', () => {
    expect(dayText('2027-01-15T00:00:00Z')).toBe('15 Jan 2027')
    expect(dayText('soon')).toBe('soon')
  })

  it('says who set the test aside, until when and why', () => {
    const q = readQuarantine(entry)
    expect(q).toEqual(entry)
    expect(q && quarantineText(q)).toBe(
      'A failure is shown and counts for nothing. Set aside by ana until 15 Jan 2027. Reason: The clock is real',
    )
  })

  it('says so when it has no end, and when the end passed', () => {
    const { until: _until, reason: _reason, ...open } = entry
    expect(quarantineText(open)).toBe(
      'A failure is shown and counts for nothing. Set aside by ana without an end.',
    )
    const ended = readQuarantine({ ...entry, expired: true })
    expect(ended && quarantineText(ended)).toBe(
      'Its quarantine ended on 15 Jan 2027, so a failure counts again. It was set aside by ana. Reason: The clock is real',
    )
  })

  it('is absent without the name of a test', () => {
    expect(readQuarantine(null)).toBeUndefined()
    expect(readQuarantine({ ...entry, name: '' })).toBeUndefined()
  })
})
