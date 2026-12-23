import { describe, expect, it } from 'vite-plus/test'
import demo from '../../../public/demo/delivery.json'
import one from '../../../public/demo/delivery/orders-api.json'
import {
  deployMeaning,
  deployName,
  deployOf,
  deployText,
  failuresOf,
  outcomeLook,
  pace,
  readDelivery,
  readings,
  pendingOf,
} from './delivery'
import { readNamed, withNamed } from './named'

const fleet = readDelivery(demo)

describe('readDelivery', () => {
  it('gives every figure the rows it was counted from', () => {
    for (const d of [fleet, readDelivery(one)]) {
      expect(d.deploys).toHaveLength(d.now.finished)
      expect(failuresOf(d.deploys)).toHaveLength(d.now.failures)
      expect(d.changes).toHaveLength(d.now.changes)
      expect(d.deploys.every((x) => x.repo !== '')).toBe(true)
      expect(d.changes.every((x) => x.repo !== '')).toBe(true)
    }
  })
  it('counts only the repositories that say what a deploy is', () => {
    const measured = fleet.repositories.filter((r) => r.definition !== null && r.now.finished > 0)
    expect(measured).toHaveLength(fleet.measured)
    expect(fleet.repositories.filter((r) => r.definition === null).every((r) => r.now.perDay === null)).toBe(
      true,
    )
  })
  it('reads a broken answer as no figure at all', () => {
    const d = readDelivery({ now: { deploys: 'many' }, repositories: [{ definition: { kind: 'magic' } }] })
    expect(d.now).toMatchObject({ deploys: 0, perDay: null, leadP50: null, failurePct: null })
    expect(d.repositories[0]).toMatchObject({ definition: null, reason: null, options: [] })
  })
})

describe('readings', () => {
  const none = readDelivery({}).now
  it('says that nothing was deployed instead of a zero', () => {
    const r = readings(none, null)
    for (const x of Object.values(r))
      expect(x).toEqual({ value: null, sub: 'No deploy finished in this range' })
  })
  it('has no time to restore while no deploy failed, and says so', () => {
    const r = readings({ ...none, finished: 3, deploys: 3, perDay: 0.5, failurePct: 0 }, null)
    expect(r.deploys.value).toBe('3.5 a week')
    expect(r.failures).toEqual({ value: '0.0%', sub: '0 of 3 deploys' })
    expect(r.restore).toEqual({ value: null, sub: 'No deploy failed' })
    expect(r.lead).toEqual({ value: null, sub: 'No deploy carried a merged pull request' })
  })
  it('puts the period before beside each figure', () => {
    const r = readings(fleet.now, fleet.before)
    for (const x of [r.deploys, r.lead, r.failures]) expect(x.sub).toMatch(/; .+ before$/)
  })
})

describe('a definition', () => {
  it('reads back what it writes, with any name in it', () => {
    for (const d of [
      { kind: 'environment', name: 'eu: production' },
      { kind: 'workflow', name: 'Build & deploy' },
      { kind: 'branch', name: 'release/1.x' },
    ] as const)
      expect(deployOf(deployText(d))).toEqual(d)
  })
  it('is none for a kind it does not know or without a name', () => {
    for (const t of ['', 'workflow', 'workflow:', ':ci', 'tag:v1', '__proto__:x'])
      expect(deployOf(t)).toBeNull()
  })
  it('is said in a sentence', () => {
    expect(deployName({ kind: 'workflow', name: 'release' })).toBe('workflow release')
    expect(deployMeaning({ kind: 'environment', name: 'production', auto: true })).toContain(
      'picked because nobody named another',
    )
    expect(deployMeaning({ kind: 'branch', name: 'main', auto: false })).toContain('push to the branch main')
    for (const look of Object.values(outcomeLook)) expect(look.why).toMatch(/\.$/)
  })
})

describe('pace', () => {
  it('use the unit people say', () => {
    expect(pace(12.4)).toEqual({ value: '12', per: 'a day' })
    expect(pace(5 / 7)).toEqual({ value: '5', per: 'a week' })
    expect(pace(0.07)).toEqual({ value: '2.1', per: 'a month' })
  })
})

describe('pendingOf', () => {
  it('counts a repository once, though its deploys and its pull requests are both being read', () => {
    const d = readDelivery({ reads: { pending: 3 }, pull_reads: { pending: 5 } })
    expect(pendingOf(d)).toBe(5)
    expect(pendingOf(fleet)).toBe(0)
  })
})

describe('what this browser counts as a deploy', () => {
  it('drops everything that is not a repository with a definition', () => {
    expect(readNamed(null)).toEqual({})
    expect(readNamed('{not json')).toEqual({})
    expect(readNamed('["o/r"]')).toEqual({})
    expect(
      readNamed(
        JSON.stringify({
          'o/r': 'workflow:release',
          'o/x': 'rm -rf',
          '../../etc': 'branch:main',
          'o/n': 5,
          'o/long': `branch:${'x'.repeat(400)}`,
        }),
      ),
    ).toEqual({ 'o/r': 'workflow:release' })
  })
  it('forgets one, replaces one, and keeps the newest hundred', () => {
    expect(withNamed({ 'o/a': 'branch:main' }, 'o/a', null)).toEqual({})
    expect(withNamed({ 'o/a': 'branch:main' }, 'o/a', 'workflow:cd')).toEqual({ 'o/a': 'workflow:cd' })
    const many = Object.fromEntries(Array.from({ length: 100 }, (_, i) => [`o/r${i}`, 'branch:main']))
    const next = withNamed(many, 'o/new', 'branch:main')
    expect(Object.keys(next)).toHaveLength(100)
    expect('o/new' in next && !('o/r0' in next)).toBe(true)
  })
})
