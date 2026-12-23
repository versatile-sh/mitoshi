import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { FlakyList } from '../../app/route'
import { rankOf } from '../e2e/heads.fixture'
import { testKey } from './derive'
import { FlakyRows } from './FlakyRows'
import type { FlakyTest } from './types'

vi.stubGlobal('location', { pathname: '/tests/flaky', search: '' })

const test = (over: Partial<FlakyTest> = {}): FlakyTest => ({
  repo: 'acme/shop',
  workflow: 'ci',
  suite: 'cart',
  name: 'adds an item',
  runs: 24,
  shas: 9,
  flips: 4,
  flip_rate: 0.444,
  last_seen: '2026-12-21T09:40:00Z',
  last_flip: '2026-12-21T09:40:00Z',
  quarantined: false,
  ...over,
})

const draw = (tests: FlakyTest[], list: FlakyList = 'flaky', over: { fleet?: boolean; open?: string } = {}) =>
  renderToStaticMarkup(
    <FlakyRows
      tests={tests}
      list={list}
      label="Tests"
      fleet={over.fleet ?? true}
      to={(t) => `/tests/flaky?open=${encodeURIComponent(testKey(t))}`}
      open={over.open}
      note={{ count: String(tests.length), about: 'The tests.' }}
    />,
  )

const heads = (out: string): string[] =>
  [...out.matchAll(/<th[^>]*>(.*?)<\/th>/g)].map((m) => (m[1] ?? '').replaceAll(/<[^>]+>/g, ''))

describe('the flaky tests', () => {
  it('says of each how often its commits failed and passed it', () => {
    const out = draw([test()])
    expect(out).toContain('44%')
    expect(out).toContain('4 of 9')
  })

  it('ends with how often, which orders them, at every width', () => {
    expect(rankOf(draw([test()]))).toBe('How often')
  })

  it('opens the history of the test and marks the one on screen', () => {
    const other = test({ name: 'pays' })
    const out = draw([test(), other], 'flaky', { open: testKey(other) })
    expect(out).toContain('open=acme%2Fshop%20cart%20adds%20an%20item')
    expect(out.match(/is-open(?!ing)/g)).toHaveLength(1)
  })

  it('gives no share to a test without a commit', () => {
    const out = draw([test({ shas: 0, flips: 0, flip_rate: 0 })])
    expect(out).not.toContain('0%')
    expect(out).not.toContain('0 of 0')
  })

  it('names the repository only among several', () => {
    expect(draw([test()])).toContain('Repository')
    expect(draw([test()], 'flaky', { fleet: false })).not.toContain('Repository')
  })
})

const held = (over: { until?: string; expired?: boolean }) =>
  test({
    quarantined: true,
    quarantine: {
      repo: 'acme/shop',
      suite: 'cart',
      name: 'adds an item',
      actor: 'ana',
      at: '2026-12-01T10:00:00Z',
      ...over,
    },
  })

describe('the tests that are set aside', () => {
  it('say who did it and until when', () => {
    const out = draw([held({ until: '2027-01-15T00:00:00Z' })], 'quarantined')
    expect(out).toContain('ana')
    expect(out).toContain('>15 Jan 2027<')
    expect(heads(out)).not.toContain('Commits')
  })

  it('say that the end has passed', () => {
    const over = held({ until: '2026-12-20T00:00:00Z', expired: true })
    expect(draw([over], 'quarantined')).toContain('Its quarantine ended on 20 Dec 2026')
    expect(draw([over], 'quarantined')).toContain('>Ended<')
    expect(draw([over], 'flaky')).toContain('>Quarantine ended<')
  })
})
