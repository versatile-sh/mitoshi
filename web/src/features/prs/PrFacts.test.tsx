import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { diffBlocks, PrFacts } from './PrFacts'
import type { PrContext, PrDetail } from './types'

const detail: PrDetail = {
  pr: {
    repo: 'o/r',
    number: 7,
    title: 't',
    author: 'amy',
    branch: 'feat/x',
    base: 'main',
    state: 'open',
    draft: false,
    url: 'https://github.com/o/r/pull/7',
    updated_at: '2026-12-18T10:00:00Z',
    head_sha: 'a'.repeat(40),
    checks: {
      total: 1,
      success: 1,
      failure: 0,
      running: 0,
      queued: 0,
      skipped: 0,
      cancelled: 0,
      state: 'success',
      required_failing: [],
    },
  },
  runs: [],
  checks: [],
}

const context = (over: Partial<PrContext> = {}): PrContext => ({
  available: true,
  closing: [
    { number: 12, title: 'Crash <b>on</b> save', state: 'OPEN', url: 'https://github.com/o/r/issues/12' },
  ],
  reviews: [{ author: 'bob', state: 'CHANGES_REQUESTED' }],
  labels: [{ name: 'perf', color: 'a2eeef' }],
  commits: 7,
  additions: 4594,
  deletions: 1248,
  changed_files: 19,
  created_at: '2026-12-17T09:12:00Z',
  ...over,
})

const html = (c: PrContext | undefined, greenIn: number | null = null, silent = false) =>
  renderToStaticMarkup(
    <PrFacts
      detail={detail}
      context={c}
      greenIn={greenIn}
      silent={silent}
      now={Date.parse('2026-12-18T12:00:00Z')}
    />,
  )

describe('diffBlocks', () => {
  it('splits five blocks by share and keeps one block for a small side', () => {
    expect(diffBlocks(4594, 1248)).toEqual(['add', 'add', 'add', 'add', 'del'])
    expect(diffBlocks(1000, 1)).toEqual(['add', 'add', 'add', 'add', 'del'])
    expect(diffBlocks(1, 1000)).toEqual(['add', 'del', 'del', 'del', 'del'])
    expect(diffBlocks(0, 0)).toEqual(['none', 'none', 'none', 'none', 'none'])
  })
})

describe('PrFacts', () => {
  it('shows the labels, size, reviewers and the issues it closes, as text', () => {
    const out = html(context(), 3600)
    expect(out).toContain('perf')
    expect(out).toContain('4,594')
    expect(out).toContain('19 changed')
    expect(out).toContain('requested changes')
    expect(out).toContain('#12 Crash &lt;b&gt;on&lt;/b&gt; save')
    expect(out).toContain('href="https://github.com/o/r/issues/12"')
  })
  it('is not green yet while no workflow ran on the latest commit', () => {
    expect(html(context(), null, true)).toContain('Not green yet')
    expect(html(context(), null)).not.toContain('Not green yet')
  })
  it('refuses a closing issue link that is not http', () => {
    const out = html(
      context({ closing: [{ number: 1, title: 't', state: 'CLOSED', url: 'javascript:alert(1)' }] }),
    )
    expect(out).not.toContain('javascript:')
    expect(out).toContain('>closed<')
  })
  it('says what is missing when GitHub did not answer, and what is empty when it did', () => {
    expect(html(context({ available: false }))).toContain('Not reported')
    const empty = html(context({ labels: [], reviews: [], closing: [] }))
    expect(empty).toContain('None')
    expect(empty).toContain('No reviews yet')
    expect(empty).toContain('No linked issues')
  })
  it('drops a label color that is not a hex value', () => {
    expect(html(context({ labels: [{ name: 'x', color: '' }] }))).not.toContain('--label-color')
  })
})
