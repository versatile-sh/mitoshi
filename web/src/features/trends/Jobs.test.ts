import { describe, expect, it } from 'vite-plus/test'
import { coverageText } from './Jobs'

const read = { runs_considered: 30, runs_analysed: 30, runs_failed: 0, truncated: false }

describe('coverageText', () => {
  it('says nothing when every run of the range was read', () => {
    expect(coverageText(read)).toBe('')
  })

  it('says how many runs stand behind the figures', () => {
    expect(coverageText({ ...read, runs_analysed: 12 })).toBe('from 12 of 30 runs')
    expect(coverageText({ ...read, runs_analysed: 12, pending: 3 })).toBe('from 12 of 30 runs, still reading')
    expect(coverageText({ ...read, truncated: true })).toBe('from the newest 30 runs')
  })
})
