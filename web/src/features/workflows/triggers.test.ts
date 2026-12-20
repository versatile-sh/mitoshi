import { describe, expect, it } from 'vite-plus/test'
import { nextOf, nextRun } from './cron'
import { jobSpots, parseTriggers, targetsJob } from './triggers'

describe('parseTriggers', () => {
  it('reads the block form with branches and a schedule list', () => {
    const t = parseTriggers(
      "name: ci\n\non:\n  push:\n    branches: [main]\n  pull_request:\n  schedule:\n    - cron: '0 3 * * 1' # weekly\n    - cron: \"30 5 * * *\"\n  workflow_dispatch:\n\njobs:\n  a:\n    runs-on: x\n",
    )
    expect(t.events).toEqual(['push', 'pull_request', 'schedule', 'workflow_dispatch'])
    expect(t.crons).toEqual(['0 3 * * 1', '30 5 * * *'])
  })

  it('reads the scalar, flow and block-list forms and keeps the other events', () => {
    expect(parseTriggers('on: push\njobs: {}').events).toEqual(['push'])
    expect(parseTriggers('on: [push, release, workflow_dispatch]\n')).toEqual({
      events: ['push', 'workflow_dispatch'],
      others: ['release'],
      crons: [],
    })
    expect(parseTriggers('on:\n  - pull_request\n  - workflow_call\njobs:\n  a: {}\n')).toEqual({
      events: ['pull_request'],
      others: ['workflow_call'],
      crons: [],
    })
  })

  it('does not read a cron or an event outside the on block', () => {
    const t = parseTriggers('on:\n  push:\njobs:\n  a:\n    steps:\n      - cron: "1 1 * * *"\n')
    expect(t).toEqual({ events: ['push'], others: [], crons: [] })
    expect(parseTriggers('name: x\n').events).toEqual([])
  })
})

describe('jobSpots and targetsJob', () => {
  const text =
    'name: ci\non: push\njobs:\n  test:\n    name: test (shard ${{ matrix.shard }})\n    runs-on: x\n    steps:\n      - name: not a job name\n  lint:\n    runs-on: x\n  build:\n    name: Build all\n'

  it('finds each job line and its display name', () => {
    expect(jobSpots(text)).toEqual([
      { id: 'test', name: 'test (shard ${{ matrix.shard }})', line: 4 },
      { id: 'lint', name: null, line: 9 },
      { id: 'build', name: 'Build all', line: 11 },
    ])
  })

  it('matches a reported target by id, name or templated matrix name', () => {
    const [test, lint, build] = jobSpots(text)
    expect(test && targetsJob('test (shard 3)', test)).toBe(true)
    expect(lint && targetsJob('lint', lint)).toBe(true)
    expect(build && targetsJob('Build all', build)).toBe(true)
    expect(lint && targetsJob('test (shard 3)', lint)).toBe(false)
  })
})

describe('nextRun', () => {
  const from = new Date('2026-12-20T10:00:00Z')

  it('finds the next daily and weekly firing in UTC', () => {
    expect(nextRun('30 5 * * *', from)?.toISOString()).toBe('2026-12-21T05:30:00.000Z')
    expect(nextRun('0 3 * * 1', from)?.toISOString()).toBe('2026-12-21T03:00:00.000Z')
    expect(nextRun('*/15 * * * *', from)?.toISOString()).toBe('2026-12-20T10:15:00.000Z')
  })

  it('supports ranges, names, and the day-of-month or weekday rule', () => {
    expect(nextRun('0 9 * * mon-fri', from)?.toISOString()).toBe('2026-12-21T09:00:00.000Z')
    expect(nextRun('0 0 1 jan *', from)?.toISOString()).toBe('2027-01-01T00:00:00.000Z')
    expect(nextRun('0 12 25 * 0', from)?.toISOString()).toBe('2026-12-20T12:00:00.000Z')
  })

  it('rejects an invalid cron and picks the earliest of several', () => {
    expect(nextRun('61 * * * *', from)).toBeNull()
    expect(nextRun('* * *', from)).toBeNull()
    expect(nextOf(['0 3 * * *', '30 10 * * *'], from)?.toISOString()).toBe('2026-12-20T10:30:00.000Z')
  })
})
