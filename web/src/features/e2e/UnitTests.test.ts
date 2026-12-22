import { describe, expect, it } from 'vite-plus/test'
import type { JobTests } from '../livetests/types'
import { unitJob } from './UnitTests'

const job = (job_id: number, failed: number): JobTests => ({
  job_id,
  seq: 1,
  t: 0,
  runner: 'go',
  done: 3,
  total: 3,
  failed,
  running: [],
  running_more: 0,
  dropped: 0,
  finished: [],
  suite: null,
  received_at: 0,
})

describe('unitJob', () => {
  it('opens the job the address names', () => {
    expect(unitJob([job(1, 0), job(2, 4)], 1)?.job_id).toBe(1)
  })

  it('opens the first job with a failure, else the first one', () => {
    expect(unitJob([job(1, 0), job(2, 4)], undefined)?.job_id).toBe(2)
    expect(unitJob([job(1, 0), job(2, 0)], 99)?.job_id).toBe(1)
    expect(unitJob([], undefined)).toBeUndefined()
  })
})
