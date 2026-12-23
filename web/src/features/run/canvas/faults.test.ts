import { describe, expect, it } from 'vite-plus/test'
import type { JobView } from '../../../model/types'
import { job } from '../testViews'
import { faultsOf, reasonsByJob } from './faults'
import { planOf } from './plan'

type Ran = Partial<JobView> & { name: string }

type Needs = Record<string, readonly string[]>

const minute = (at: number): string => `2026-12-18T00:${String(at).padStart(2, '0')}:00Z`

const passed = { conclusion: 'success', completed_at: minute(1) } as const

const failed = (at: number) => ({ conclusion: 'failure', completed_at: minute(at) }) as const

const skipped = { conclusion: 'skipped', completed_at: minute(9) } as const

const planned = (ran: Ran[], needs: Needs = {}) => {
  const jobs = ran.map((r, i) => job({ id: i + 1, ...r }))
  const idOf = (name: string): string => {
    const at = ran.findIndex((r) => r.name === name)
    return ran[at]?.group ? `${ran[at].group}#${at}` : name
  }
  return planOf(jobs, {
    nodes: ran.map((r, i) => ({ id: idOf(r.name), jobs: [i + 1], group: r.group ?? '' })),
    edges: Object.entries(needs).flatMap(([to, all]) => all.map((n) => ({ from: idOf(n), to: idOf(to) }))),
  })
}

const shop = planned(
  [
    { name: 'Build', ...passed },
    { name: 'API tests', ...passed },
    { name: 'Browser tests', ...failed(8) },
    { name: 'Deploy preview', ...skipped },
    { name: 'All checks', ...failed(10) },
  ],
  {
    'API tests': ['Build'],
    'Browser tests': ['Build'],
    'Deploy preview': ['API tests', 'Browser tests'],
    'All checks': ['Deploy preview'],
  },
)

describe('what went wrong in a run', () => {
  it('begins at the job that failed by itself, and says what came after it', () => {
    const { first, after, line } = faultsOf(shop)
    expect([...first]).toEqual(['Browser tests'])
    expect([...after]).toEqual(['Deploy preview', 'All checks'])
    expect(line).toBe('Browser tests failed. After that, Deploy preview was skipped and All checks failed.')
  })

  it('is said beside each job that came after it, and not beside the one where it began', () => {
    const { reasons } = faultsOf(shop)
    expect([...reasons]).toEqual([
      ['Deploy preview', 'after Browser tests failed'],
      ['All checks', 'after Browser tests failed'],
    ])
  })

  it('names the job of a matrix, and tells a cancelled one from one that failed', () => {
    const { reasons, line } = faultsOf(
      planned(
        [
          { name: 'port (mac)', group: 'port', conclusion: 'cancelled', completed_at: minute(20) },
          { name: 'port (win)', group: 'port', ...passed },
          { name: 'check', ...failed(3) },
          { name: 'race (1)', group: 'race', ...passed },
          { name: 'race (2)', group: 'race', ...failed(5) },
          { name: 'race-check', ...failed(6) },
          { name: 'port-check', ...failed(21) },
        ],
        { 'race-check': ['race (1)', 'race (2)'], 'port-check': ['port (mac)', 'port (win)'] },
      ),
    )
    expect(line).toBe(
      'check and race 2 failed, port mac was cancelled. After that, race-check and port-check failed.',
    )
    expect(reasons.get('port-check')).toBe('after port mac was cancelled')
  })

  it('counts the jobs of a matrix where more than one ended that way', () => {
    const cut = { conclusion: 'cancelled', completed_at: minute(6) } as const
    const plan = planned(
      [
        { name: 'race (1)', group: 'race', ...failed(5) },
        { name: 'race (2)', group: 'race', ...failed(5) },
        { name: 'race (3)', group: 'race', ...passed },
        { name: 'port (mac)', group: 'port', ...cut },
        { name: 'port (win)', group: 'port', ...cut },
        { name: 'gate', ...failed(7) },
      ],
      { gate: ['race (1)', 'race (2)', 'race (3)'] },
    )
    expect(faultsOf(plan).line).toBe(
      '2 race jobs failed and 2 port jobs were cancelled. After that, gate failed.',
    )
    expect(faultsOf(plan).reasons.get('gate')).toBe('after 2 race jobs failed')
  })

  it('counts the jobs that are too many to name', () => {
    const many = Array.from('abcde', (name): Ran => ({ name, ...failed(2) }))
    expect(faultsOf(planned(many)).line).toBe('a, b and 3 more failed.')
  })

  it('is nothing in a run that passed', () => {
    const { first, reasons, line } = faultsOf(planned([{ name: 'a', ...passed }]))
    expect([first.size, reasons.size, line]).toEqual([0, 0, ''])
  })
})

describe('why a job was skipped in a run without a failure', () => {
  const { reasons } = faultsOf(
    planned(
      [
        { name: 'Build', ...passed },
        { name: 'Release', ...skipped },
        { name: 'Announce', ...skipped },
        { name: 'Nightly', ...skipped },
      ],
      { Release: ['Build'], Announce: ['Release'] },
    ),
  )

  it('is its own condition where all it waited for passed', () => {
    expect(reasons.get('Release')).toBe('by its own condition')
  })

  it('is the skipped job before it', () => {
    expect(reasons.get('Announce')).toBe('after Release was skipped')
  })

  it('stays open while nobody knows what it waited for', () => {
    expect(reasons.has('Nightly')).toBe(false)
  })

  it('stays open where the run was cancelled', () => {
    const cut = planned(
      [
        { name: 'Build', ...passed },
        { name: 'Lint', conclusion: 'cancelled' },
        { name: 'Release', ...skipped },
      ],
      { Release: ['Build'] },
    )
    expect(faultsOf(cut).reasons.has('Release')).toBe(false)
  })
})

describe('the reasons by job', () => {
  it('leave out the jobs of a matrix that passed', () => {
    const plan = planned(
      [
        { name: 'Build', ...failed(2) },
        { name: 'gate (1)', group: 'gate', ...failed(3) },
        { name: 'gate (2)', group: 'gate', ...passed },
      ],
      { 'gate (1)': ['Build'], 'gate (2)': ['Build'] },
    )
    expect([...reasonsByJob(plan.boxes, faultsOf(plan))]).toEqual([[2, 'after Build failed']])
  })
})
