import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { announce, dismissNotice, noticeStore } from './notices'
import type { Follow } from './types'

const ended = (id: number, conclusion: Follow['conclusion']): Follow => ({
  repo: 'versatile-sh/vtc',
  id,
  attempt: 1,
  number: id,
  workflow: 'ci',
  title: '',
  branch: '',
  status: 'completed',
  conclusion,
  startedAt: '',
  endedAt: '',
  jobsDone: 1,
  jobsTotal: 1,
  jobsFailed: 0,
  expectedS: 0,
  sinks: [],
  note: '',
})

const shown = (): number[] => noticeStore.get().map((n) => n.follow.id)

beforeEach(() => {
  vi.useFakeTimers()
  noticeStore.set([])
})
afterEach(() => vi.useRealTimers())

describe('the notices of followed runs', () => {
  it('leave by themselves when the run did not fail', () => {
    announce([ended(1, 'success')])
    expect(shown()).toEqual([1])
    vi.advanceTimersByTime(20_000)
    expect(shown()).toEqual([])
  })
  it('stay until they are closed when the run failed', () => {
    announce([ended(2, 'failure')])
    vi.advanceTimersByTime(600_000)
    expect(shown()).toEqual([2])
    dismissNotice('versatile-sh/vtc#2/1')
    vi.advanceTimersByTime(1000)
    expect(shown()).toEqual([])
  })
  it('name a run once and keep the newest four', () => {
    announce([1, 2, 3, 4, 5].map((id) => ended(id, 'failure')))
    announce([ended(4, 'failure')])
    expect(shown()).toEqual([4, 5, 3, 2])
  })
})
