import { describe, expect, it } from 'vite-plus/test'
import type { QueueGroup } from '../../model/types'
import { jobsByLabel } from './shares'

describe('jobsByLabel', () => {
  it('counts the jobs of each queue label', () => {
    const group: QueueGroup = {
      label: 'self-hosted',
      kind: 'self-hosted',
      jobs: 7,
      wait_p50_s: 1,
      wait_p95_s: 2,
      wait_max_s: 3,
      exec_p50_s: 4,
      exec_p95_s: 5,
    }
    expect(jobsByLabel([group])).toEqual([{ key: 'self-hosted', label: 'self-hosted', value: 7 }])
  })
})
