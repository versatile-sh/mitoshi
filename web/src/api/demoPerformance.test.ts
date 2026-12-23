import { describe, expect, it } from 'vite-plus/test'
import { refClasses } from '../lib/refClass'
import { performanceFile } from './demoPerformance'
import { createTransport, demoRepos } from './transport'

const files = new Set(
  Object.keys(import.meta.glob('../../public/demo/**/*.json')).map((p) => p.replace('../../public', '')),
)

const missing = (asked: readonly (readonly [path: string, params: Record<string, string>])[]) =>
  asked.map(([path, params]) => performanceFile(path, params) ?? '').filter((file) => !files.has(file))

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
    for (const path of [
      'stats',
      'queue',
      'queue/plan',
      'tuning/storage',
      'trends/fleet',
      'delivery',
      'tuning',
      'cost/window',
      'cost/month',
      'flaky',
      'tests/profile',
      'interface',
    ])
      expect(performanceFile(path)).toBeNull()
    expect(performanceFile('runs', { repo: 'versatile-sh/vtc' })).toBeNull()
  })

  it('names files that exist', () => {
    const repo = 'versatile-sh/web-shop'
    expect(
      missing([
        ['stats', { repo }],
        ['queue', { repo }],
        ['queue/plan', { repo }],
        ['tuning/storage', { repo }],
        ['trends/fleet', { repo }],
        ['delivery', { repo }],
        ['delivery', { repo, deploy: 'workflow:ci' }],
      ]),
    ).toEqual([])
  })

  it('has an answer for each workflow, in every repository and in each one, also where it never ran', () => {
    for (const workflow of ['ci', 'lint', 'pages', 'release']) {
      expect(missing([['trends/fleet', { workflow }]])).toEqual([])
      for (const repo of demoRepos)
        expect(
          missing([
            ['trends/fleet', { repo, workflow }],
            ['tuning/whatif', { repo, workflow }],
          ]),
        ).toEqual([])
    }
  })

  it('has the money of each branch type, in every repository and workflow and in each one', () => {
    for (const repo of ['', ...demoRepos])
      for (const workflow of ['', 'ci', 'lint', 'pages', 'release'])
        for (const ref of ['', ...refClasses]) {
          if (!repo && !workflow && !ref) continue
          expect(
            missing([
              ['cost/window', { repo, workflow, ref }],
              ['cost/month', { repo, workflow, ref }],
            ]),
          ).toEqual([])
        }
  })

  it('never leaves the folder of the samples', () => {
    const file = performanceFile('delivery', { repo: 'o/..', deploy: 'workflow:../../secret' })
    expect(file).toBe('/demo/delivery/../workflow-..%2F..%2Fsecret.json')
    expect(new URL(file ?? '', 'https://host/').pathname.startsWith('/demo/')).toBe(true)
  })
})
