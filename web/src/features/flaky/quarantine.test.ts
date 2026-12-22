import { describe, expect, it } from 'vite-plus/test'
import { dayText, endOf, endText, quarantineTarget, quarantineText, termText } from './quarantine'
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

  it('ends at the start of a day, so it says the same day to every reader', () => {
    const now = Date.parse('2026-12-22T19:30:00Z')
    expect(endOf('7', now)).toBe('2026-12-29T00:00:00.000Z')
    expect(endOf('none', now)).toBeNull()
    expect([termText('30', now), termText('none', now)]).toEqual(['21 Jan 2027, in 30 days', 'No end'])
  })

  it('tells its end in the few words of a row', () => {
    expect(endText(entry)).toBe('until 15 Jan 2027')
    expect(endText({ ...entry, expired: true })).toBe('ended 15 Jan 2027')
    expect(endText({})).toBe('no end')
  })

  it('names a test of a run by its file and its titles, on one line', () => {
    const test = { framework: 'pytest', spec: 'tests/test_a.py', title_path: ['TestCart', 'pays\n  [eur]'] }
    expect(quarantineTarget('o/r', test)).toEqual({
      repo: 'o/r',
      suite: 'tests/test_a.py',
      name: 'TestCart › pays [eur]',
      stack: 'pytest',
    })
  })

  it('is absent without the name of a test', () => {
    expect(readQuarantine(null)).toBeUndefined()
    expect(readQuarantine({ ...entry, name: '' })).toBeUndefined()
  })
})
