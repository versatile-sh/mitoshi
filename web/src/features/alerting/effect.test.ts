import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import {
  draftText,
  effectText,
  flaggedRuns,
  sumOf,
  triedDraft,
  triedNothing,
  triedNow,
  unjudgedText,
} from './effect'
import type { Effect } from './types'

const run = (id: number): RunSummary => ({
  provider: 'github',
  repo: 'acme/shop',
  id,
  attempt: 1,
  number: id,
  workflow: 'ci',
  branch: 'main',
  event: 'push',
  title: `Change ${id}`,
  actor: 'dev',
  url: '',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T12:00:00Z',
  duration_s: 60,
  findings: 0,
  jobs_done: 1,
  jobs_total: 1,
})

const effect: Effect = {
  runs: [run(3), run(2), run(1)],
  pending: 0,
  failed: 0,
  detectors: { PAR001: [1, null, 0] },
}

describe('what a rule says about the last runs', () => {
  it('counts the runs it flags among the ones it could judge', () => {
    expect(sumOf([2, 0, null, 1])).toEqual({ runs: 4, judged: 3, flagged: 2 })
    expect(effectText([2, 0, 0, 1])).toBe('Flags 2 of the last 4 runs')
    expect(effectText([2, 0, null, 1])).toBe('Flags 2 of 3 runs')
    expect(unjudgedText([2, 0, null, 1])).toBe(
      '1 run left out: no measurements, or too few earlier runs to compare with',
    )
    expect(unjudgedText([2, 0])).toBe('')
  })

  it('compares a draft with what is in force', () => {
    expect(draftText([1, 1, 1], [0, 0, 1])).toBe('Would flag 3 of the last 3 runs, 1 now')
    expect(draftText([1, 0], [0, 1])).toBe('Would flag 1 of the last 2 runs')
  })

  it('says when there is nothing to judge', () => {
    expect(effectText([])).toBe('No finished run to try it on yet')
    expect(draftText([null, null], undefined)).toBe('The last runs do not hold what it reads')
  })

  it('keeps one hollow mark for each run while it has nothing to say', () => {
    const waiting = [
      triedNow(effect, 'NEW'),
      triedNow(effect, 'PAR001', 'Set a condition'),
      triedNothing(effect),
    ]
    for (const tried of waiting) expect(tried.counts).toEqual([null, null, null])
    expect(waiting[1]?.text).toBe('Set a condition')
    expect(triedNow(undefined, 'PAR001').text).toBe('Reading the last runs')
    expect(triedNow({ ...effect, runs: [], detectors: {} }, 'NEW').text).toBe(
      'No finished run to try it on yet',
    )
  })
})

describe('the runs a rule flags', () => {
  it('are the ones with a finding, the newest first', () => {
    expect(flaggedRuns(triedNow(effect, 'PAR001')).map((f) => f.run.id)).toEqual([3])
  })

  it('name the job and the step of a draft where the server found them', () => {
    const tried = triedDraft({
      ...effect,
      draft: [0, 2, 1],
      examples: [{ run: 1, job: 'build', step: 'lint', title: '', severity: 'low' }],
    })
    expect(flaggedRuns(tried).map((f) => [f.run.id, f.found, f.place])).toEqual([
      [2, 2, 'build / lint'],
      [1, 1, ''],
    ])
  })
})
