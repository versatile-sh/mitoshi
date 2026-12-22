import { describe, expect, it } from 'vite-plus/test'
import { performanceFile } from './demoPerformance'

const files = new Set(
  Object.keys(import.meta.glob('../../public/demo/**/*.json')).map((p) => p.replace('../../public/', '')),
)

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
    expect(file).toBe('demo/delivery/../workflow-..%2F..%2Fsecret.json')
    expect(new URL(file ?? '', 'https://host/').pathname.startsWith('/demo/')).toBe(true)
  })
})
