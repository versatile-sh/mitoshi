import { describe, expect, it } from 'vite-plus/test'
import { performanceFile } from './demoPerformance'
import { createTransport } from './transport'

const files = new Set(
  Object.keys(import.meta.glob('../../public/demo/**/*.json')).map((p) => p.replace('../../public', '')),
)

describe('a page of the Performance group', () => {
  it('asks for a list as the same name once for each value', () => {
    const { url } = createTransport('local')
    expect(
      url({ path: 'tuning/whatif', params: { repo: 'o/r', edit: ['cache:unit', 'shards:e2e:4'] } }),
    ).toBe('/api/tuning/whatif?repo=o%2Fr&edit=cache%3Aunit&edit=shards%3Ae2e%3A4')
    expect(url({ path: 'delivery', params: { since: '14d', deploy: [] } })).toBe('/api/delivery?since=14d')
  })
})

describe('performanceFile', () => {
  it('leaves an answer for every repository to the plain file', () => {
    for (const path of ['queue/plan', 'tuning/storage', 'trends/fleet', 'delivery', 'tuning'])
      expect(performanceFile(path)).toBeNull()
    expect(performanceFile('runs', { repo: 'versatile-sh/vtc' })).toBeNull()
  })

  it('names files that exist', () => {
    const repo = 'versatile-sh/web-shop'
    for (const [path, params] of [
      ['queue/plan', { repo }],
      ['tuning/storage', { repo }],
      ['trends/fleet', { repo }],
      ['trends/fleet', { repo, workflow: 'ci' }],
      ['tuning/whatif', { repo, workflow: 'ci' }],
      ['delivery', { repo }],
      ['delivery', { repo, deploy: 'workflow:ci' }],
    ] as const) {
      const file = performanceFile(path, params)
      expect(files.has(file ?? ''), `${file}`).toBe(true)
    }
  })

  it('never leaves the folder of the samples', () => {
    const file = performanceFile('delivery', { repo: 'o/..', deploy: 'workflow:../../secret' })
    expect(file).toBe('/demo/delivery/../workflow-..%2F..%2Fsecret.json')
    expect(new URL(file ?? '', 'https://host/').pathname.startsWith('/demo/')).toBe(true)
  })
})
