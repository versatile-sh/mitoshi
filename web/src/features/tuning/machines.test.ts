import { describe, expect, it } from 'vite-plus/test'
import demoRunners from '../../../public/demo/tuning/runners.json'
import demoFleet from '../../../public/demo/tuning/storage.json'
import demoStorage from '../../../public/demo/tuning/storage/web-shop.json'
import { pickJobs, readRunners, verdictText, type SizedJob } from './runners'
import { fullness, payText, readStorage, type CachePay } from './storage'

const { jobs } = readRunners(demoRunners)

const count = (f: Parameters<typeof pickJobs>[1]): number => pickJobs(jobs, f).length

describe('the runner of each job', () => {
  it('is split into jobs to change, with samples and without', () => {
    expect(count('sampled') + count('unknown')).toBe(count('all'))
    expect(count('change')).toBeGreaterThan(0)
    expect(count('change')).toBeLessThanOrEqual(count('sampled'))
  })
  it('has no usage and no size for a job nobody measured', () => {
    for (const j of pickJobs(jobs, 'unknown')) {
      expect(j.usage).toBeNull()
      expect(j.class).toBe('')
      expect(verdictText(j).text).toBe('No samples')
    }
  })
  it('says why for every verdict, and names the runner when one is known', () => {
    const [job] = pickJobs(jobs, 'change')
    if (!job) throw new Error('no job to change')
    for (const verdict of ['memory', 'smaller', 'larger', 'right', 'no_samples'] as const) {
      const named: SizedJob = { ...job, verdict, class: 'linux-4-cores' }
      expect(verdictText(named).why).toMatch(/\.$/)
      expect(verdictText({ ...named, class: '' }).text).not.toBe('')
      if (verdict === 'memory' || verdict === 'smaller' || verdict === 'larger')
        expect(verdictText(named).text).toBe('linux-4-cores')
    }
    expect(verdictText({ ...job, verdict: 'smaller', needCores: 1 }).why).toContain('1 core and')
  })
  it('takes a verdict it does not know for a job without samples', () => {
    const r = readRunners({ jobs: [{ job: 'a', sizing: { verdict: 'gigantic' } }, null] })
    expect(r.jobs[0]).toMatchObject({ verdict: 'no_samples', usage: null, machines: 1 })
  })
})

describe('caches and storage', () => {
  const one = readStorage(demoStorage)
  it('is near the limit from 80 percent and evicting from 100', () => {
    expect([79.9, 80, 99.9, 100, 140].map((p) => fullness(p).text)).toEqual([
      'Has room',
      'Near the limit',
      'Near the limit',
      'Evicting',
      'Evicting',
    ])
  })
  it('lists families that hold every entry read', () => {
    const { caches, artifacts } = one
    expect(caches?.families.reduce((n, f) => n + f.entries, 0)).toBe(caches?.listed)
    expect(artifacts?.families.reduce((n, f) => n + f.entries, 0)).toBe(artifacts?.listed)
  })
  it('gives the use of every repository without opening one', () => {
    const fleet = readStorage(demoFleet)
    expect(fleet.usage.length).toBeGreaterThan(1)
    expect(fleet.caches).toBeNull()
  })
  it('keeps the reason when the token may not read them', () => {
    const r = readStorage({ caches: null, caches_reason: 'The token may not read the caches.' })
    expect(r).toMatchObject({ caches: null, cachesReason: 'The token may not read the caches.' })
  })
  it('says that a cache pays only when a hit and a miss were seen', () => {
    const pay: CachePay = {
      workflow: 'ci',
      job: 'unit',
      jobs: 9,
      restoreS: 4,
      saveS: 1,
      withS: 10,
      withoutS: 60,
      hitPct: 80,
      netS: 35,
    }
    expect(payText(pay).text).toBe('Pays')
    expect(payText({ ...pay, netS: -8 }).text).toBe('Costs time')
    expect(payText({ ...pay, netS: 0.4 }).text).toBe('Even')
    expect(payText({ ...pay, netS: null }).text).toBe('Not known')
  })
})
