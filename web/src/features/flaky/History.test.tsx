import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { commitsOf } from './derive'
import { Commits } from './History'
import type { FlakyTest, Observation } from './types'

const seen = (over: Partial<Observation>): Observation => ({
  run_id: 1,
  attempt: 1,
  sha: 'a1b2c3d4e5',
  workflow: 'ci',
  branch: 'main',
  at: '2026-12-01T09:40:00Z',
  status: 'passed',
  flip: false,
  ...over,
})

const test: FlakyTest = {
  repo: 'acme/shop',
  workflow: 'ci',
  suite: 'cart',
  name: 'adds an item',
  runs: 4,
  shas: 2,
  flips: 1,
  flip_rate: 0.5,
  last_seen: '2026-12-01T09:40:00Z',
  last_flip: '2026-12-01T09:40:00Z',
  quarantined: false,
}

const draw = (all: Observation[]): string =>
  renderToStaticMarkup(
    <Commits test={test} commits={commitsOf(all)} now={Date.parse('2026-12-01T10:40:00Z')} />,
  )

describe('commitsOf', () => {
  it('puts the runs of one commit together and says when it failed and passed', () => {
    const groups = commitsOf([
      seen({ run_id: 4, flip: true }),
      seen({ run_id: 3, status: 'failed', flip: true }),
      seen({ run_id: 2, sha: 'ffff', branch: 'feat/x' }),
    ])
    expect(groups.map((g) => [g.sha, g.branch, g.both, g.runs.map((r) => r.id)])).toEqual([
      ['a1b2c3d4e5', 'main', true, [4, 3]],
      ['ffff', 'feat/x', false, [2]],
    ])
  })

  it('leaves a run with no commit alone', () => {
    expect(commitsOf([seen({ run_id: 1, sha: '' }), seen({ run_id: 2, sha: '' })])).toHaveLength(2)
  })
})

describe('Commits', () => {
  it('names a commit once and a run once, with both of its results', () => {
    const out = draw([
      seen({ run_id: 51, attempt: 2, flip: true }),
      seen({ run_id: 51, status: 'failed', flip: true }),
    ])
    expect(out.match(/a1b2c3d/g)).toHaveLength(1)
    expect(out).toContain('Failed and passed')
    expect(out.match(/class="fk-run"/g)).toHaveLength(1)
    expect(out).toContain('failed, then passed · attempt 2')
  })

  it('says of a test that passed on a retry inside one run just that', () => {
    expect(draw([seen({ flip: true })])).toContain('Passed on a retry')
  })
})
