import { describe, expect, it } from 'vite-plus/test'
import { aJob, aSummary, aView } from './context.fixture'
import { followFrom } from './followFrom'

const going = aSummary({ status: 'in_progress', title: 'fix: the cart', jobs_done: 3, jobs_total: 12 })

describe('followFrom', () => {
  it('starts from the row of a list, with what the row knows', () => {
    expect(followFrom(going, undefined)).toMatchObject({
      repo: 'acme/web',
      id: 42,
      title: 'fix: the cart',
      status: 'in_progress',
      startedAt: '2026-12-22T10:00:00Z',
      jobsDone: 3,
      jobsTotal: 12,
      sinks: [],
    })
  })

  it('counts the jobs of the run when its page was read', () => {
    const view = aView([aJob(1), aJob(2, { status: 'in_progress' })], { status: 'in_progress' })
    expect(followFrom(going, view)).toMatchObject({ jobsDone: 1, jobsTotal: 2 })
  })
})
