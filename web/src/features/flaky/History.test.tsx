import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { commitsOf } from './derive'
import { Commits } from './History'
import type { FlakyTest, Observation } from './types'

const seen = (over: Partial<Observation>): Observation => ({
  run_id: 1,
  attempt: 1,
  run_number: 0,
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
  it('has one row for a run with both results, and says so once', () => {
    const out = draw([
      seen({ run_id: 51, run_number: 812, attempt: 2, flip: true }),
      seen({ run_id: 51, run_number: 812, status: 'failed', flip: true }),
    ])
    expect(out.match(/data-label="Run"/g)).toHaveLength(1)
    expect(out.match(/Failed and passed/g)).toHaveLength(1)
    expect(out).toContain('main · attempt 2')
  })

  it('keeps the runs of a commit together, each with the commit and that it failed and passed', () => {
    const out = draw([
      seen({ run_id: 53, sha: 'ffff', branch: 'feat/x' }),
      seen({ run_id: 52, flip: true }),
      seen({ run_id: 51, status: 'failed', flip: true }),
    ])
    expect(out.match(/data-label="Run"/g)).toHaveLength(3)
    expect(out.match(/Failed and passed/g)).toHaveLength(2)
    expect(out.match(/data-label="Commit"[^>]*>a1b2c3d</g)).toHaveLength(2)
  })

  it('calls a run by its workflow and number, and by its id only when nobody knows the number', () => {
    expect(draw([seen({ run_id: 51, run_number: 812 })])).toContain('ci #812')
    expect(draw([seen({ run_id: 51, run_number: 812 })])).not.toContain('id 51')
    expect(draw([seen({ run_id: 51 })])).toContain('ci id 51')
  })

  it('says of a test that passed on a retry inside one run just that', () => {
    expect(draw([seen({ flip: true })])).toContain('Passed on a retry')
  })
})
