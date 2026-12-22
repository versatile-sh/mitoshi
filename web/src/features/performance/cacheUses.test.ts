import { describe, expect, it } from 'vite-plus/test'
import demoRun from '../../../public/demo/run.json'
import demo from '../../../public/demo/run/cache.json'
import { cacheLook, cacheOfJob, cacheOfStep, cacheSizeAndTime, readRunCaches } from './cacheUses'

const caches = readRunCaches(demo)
const step = (result: string, n: number, more: object = {}) => ({ step: n, result, key: 'k', ...more })
const run = (...uses: object[]) => readRunCaches({ jobs: [{ job_id: 7, state: 'read', uses }] })

describe('the caches of a run', () => {
  it('belong to steps that the run of the sample has', () => {
    const steps = new Map(demoRun.run.jobs.map((j) => [j.id, new Set(j.steps.map((s) => s.number))]))
    expect(caches.jobs).toHaveLength(steps.size)
    for (const j of caches.jobs)
      for (const u of j.uses) expect(steps.get(j.jobId)?.has(u.step), `${j.name} ${u.step}`).toBe(true)
  })

  it('show a hit, a partial hit and a miss in the sample', () => {
    const seen = new Set(caches.jobs.flatMap((j) => j.uses.map((u) => u.result)))
    for (const r of ['exact', 'partial', 'missed', 'saved', 'kept'] as const)
      expect(seen.has(r), r).toBe(true)
  })

  it('give a step its worst cache, and a job its worst restore', () => {
    const r = run(step('exact', 2), step('missed', 2), step('partial', 3), step('saved', 9))
    expect(cacheOfStep(r, 7, 2)?.result).toBe('missed')
    expect(cacheOfStep(r, 7, 3)?.result).toBe('partial')
    expect(cacheOfStep(r, 7, 9)?.result).toBe('saved')
    expect(cacheOfStep(r, 7, 4)).toBeNull()
    expect(cacheOfJob(r, 7)?.result).toBe('missed')
    expect(cacheOfJob(run(step('saved', 9)), 7)).toBeNull()
    expect(cacheOfJob(r, 8)).toBeNull()
  })

  it('say the size and the time only as far as the log does', () => {
    const [u] = run(step('exact', 2, { size_bytes: 121_794_608, ms: 3474 })).jobs[0]?.uses ?? []
    if (!u) throw new Error('no use')
    expect(cacheSizeAndTime(u)).toMatch(/^1\d\d(\.\d)? M\S+ in 3/)
    expect(cacheSizeAndTime({ ...u, ms: null })).not.toContain(' in ')
    expect(cacheSizeAndTime({ ...u, sizeBytes: null, ms: null })).toBe('')
  })

  it('have a word beside every colour', () => {
    for (const l of Object.values(cacheLook)) {
      expect(l.text).toMatch(/^(Cache|Partial)/)
      expect(l.why).toMatch(/\.$/)
    }
  })

  it('drop a result nobody knows, and take a state nobody knows for one that was not read', () => {
    const r = readRunCaches({ jobs: [{ job_id: 1, state: 'magic', uses: [step('teleported', 1), null] }] })
    expect(r.jobs[0]).toMatchObject({ state: 'unread', uses: [] })
    expect(readRunCaches('no')).toEqual({ jobs: [], pending: 0, reason: '' })
  })
})
