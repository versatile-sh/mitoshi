import { describe, expect, it } from 'vite-plus/test'
import type { JobView, StepView } from '../../model/types'
import { chainOf, longestLinks } from './chain'
import { job, view } from './testViews'

const at = (s: number): string => new Date(Date.UTC(2026, 11, 18) + s * 1000).toISOString()

const ran = (id: number, from: number, to: number, over: Partial<JobView> = {}): JobView =>
  job({
    id,
    name: `job ${id}`,
    critical: true,
    created_at: at(0),
    started_at: at(from),
    duration_s: to - from,
    queue_s: from,
    ...over,
  })

const waiting = (id: number, queue_s: number): JobView =>
  job({ id, status: 'queued', conclusion: '', created_at: at(20), started_at: null, duration_s: 0, queue_s })

const step = (number: number, duration_s: number, status: StepView['status'] = 'completed'): StepView => ({
  number,
  name: `Run step ${number}`,
  status,
  conclusion: status === 'completed' ? 'success' : '',
  duration_s,
  pct_of_job: 0,
  kind: 'other',
})

const times = (jobs: JobView[], status?: 'completed', d = 0) =>
  chainOf(view(jobs, status), d).links.map((l) => [l.job.id, l.waitFrom, l.runFrom, l.runTo])

const stepIn = (over: Partial<JobView>, d = 0) =>
  chainOf(view([ran(1, 0, 60, over)], 'completed'), d).links[0]?.step

describe('chainOf', () => {
  it('puts the jobs of the longest path one after the other, each with the wait before it', () => {
    const jobs = [ran(3, 90, 100), ran(1, 5, 20), ran(2, 30, 80), ran(9, 10, 40, { critical: false })]
    expect(times(jobs, 'completed')).toEqual([
      [1, 0, 5, 20],
      [2, 20, 30, 80],
      [3, 80, 90, 100],
    ])
  })

  it('splits the whole time of the run in work and waiting', () => {
    const chain = chainOf(view([ran(1, 5, 20), ran(2, 30, 80)], 'completed'), 0)
    expect(chain).toMatchObject({ span: 80, work_s: 65, wait_s: 15 })
  })

  it('has nothing to show before a job was made', () => {
    expect(chainOf(view([], 'completed'), 0)).toEqual({ links: [], span: 0, work_s: 0, wait_s: 0 })
  })

  describe('while the run goes on', () => {
    const running = ran(2, 30, 40, { status: 'in_progress', conclusion: '' })

    it('lets the job that runs grow with the clock', () => {
      expect(times([ran(1, 5, 20), running], undefined, 7).at(-1)).toEqual([2, 20, 30, 47])
    })

    it('ends with the job that runs, not with one that waits beside it', () => {
      expect(times([ran(1, 5, 20), running, waiting(4, 60)]).at(-1)?.[0]).toBe(2)
    })

    it('ends with the job that waits longest when nothing on the path runs', () => {
      const chain = chainOf(view([ran(1, 5, 20), waiting(4, 3), waiting(5, 9)]), 0)
      expect(chain.links.map((l) => l.job.id)).toEqual([1, 5])
      expect(chain.links.at(-1)?.runTo).toBe(chain.links.at(-1)?.runFrom)
      expect(chain.work_s).toBe(15)
    })
  })

  describe('the step it names', () => {
    it('is the longest one of a job that ended', () => {
      expect(stepIn({ step_views: [step(1, 4), step(2, 50), step(3, 6)] })).toEqual({
        name: 'step 2',
        seconds: 50,
        now: false,
      })
    })

    it('is the one that runs now, however short', () => {
      expect(
        stepIn({ status: 'in_progress', step_views: [step(1, 40), step(2, 3, 'in_progress')] }, 5),
      ).toMatchObject({ name: 'step 2', now: true })
    })

    it('is missing where no step has a time', () => {
      expect(stepIn({ step_views: [step(1, 0)] })).toBeNull()
      expect(stepIn({})).toBeNull()
    })
  })
})

describe('longestLinks', () => {
  it('keeps the longest ones in the order of time', () => {
    const { links } = chainOf(view([ran(1, 0, 50), ran(2, 50, 52), ran(3, 60, 100)], 'completed'), 0)
    expect(longestLinks(links, 2).map((l) => l.job.id)).toEqual([1, 3])
    expect(longestLinks(links, 9)).toEqual(links)
  })
})
