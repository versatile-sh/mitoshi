import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { diffBlocks, needsReviewers, PrAbout } from './PrAbout'
import { prSummary } from './testData'
import type { PrContext } from './types'

vi.stubGlobal('location', { pathname: '/', search: '' })

const context = (over: Partial<PrContext> = {}): PrContext => ({
  available: true,
  closing: [
    { number: 12, title: 'Crash <b>on</b> save', state: 'OPEN', url: 'https://github.com/o/r/issues/12' },
  ],
  reviews: [
    { author: 'bob', state: 'CHANGES_REQUESTED' },
    { author: 'cy', state: 'APPROVED' },
  ],
  labels: [{ name: 'perf', color: 'a2eeef' }],
  commits: 7,
  additions: 4594,
  deletions: 1248,
  changed_files: 19,
  created_at: '2026-12-17T09:12:00Z',
  body: 'Shards are cut by time.',
  ...over,
})

const html = (c: PrContext | undefined): string =>
  renderToStaticMarkup(<PrAbout pr={prSummary()} context={c} room now={Date.parse('2026-12-18T12:00:00Z')} />)

describe('diffBlocks', () => {
  it('splits five blocks by share and keeps one block for a small side', () => {
    expect(diffBlocks(4594, 1248)).toEqual(['add', 'add', 'add', 'add', 'del'])
    expect(diffBlocks(1000, 1)).toEqual(['add', 'add', 'add', 'add', 'del'])
    expect(diffBlocks(1, 1000)).toEqual(['add', 'del', 'del', 'del', 'del'])
    expect(diffBlocks(0, 0)).toEqual(['none', 'none', 'none', 'none', 'none'])
  })
})

describe('needsReviewers', () => {
  it('leaves out one reviewer who decided, for the state of the review names them', () => {
    expect(needsReviewers(context({ reviews: [{ author: 'bob', state: 'APPROVED' }] }))).toBe(false)
    expect(needsReviewers(context({ reviews: [{ author: 'bob', state: 'COMMENTED' }] }))).toBe(true)
    expect(needsReviewers(context())).toBe(true)
  })
})

describe('PrAbout', () => {
  it('shows the labels, the size, the reviewers, the issues it closes and the description, as text', () => {
    const out = html(context())
    expect(out).toContain('perf')
    expect(out).toContain('4,594')
    expect(out).toContain('7 commits')
    expect(out).toMatch(/href="\/pr\/o\/r\/7\?tab=files"[^>]*>19 files</)
    expect(out).toContain('requested changes')
    expect(out).toContain('#12 Crash &lt;b&gt;on&lt;/b&gt; save')
    expect(out).toContain('href="https://github.com/o/r/issues/12"')
    expect(out).toContain('Shards are cut by time.')
  })
  it('refuses a closing issue link that is not http', () => {
    const out = html(
      context({ closing: [{ number: 1, title: 't', state: 'CLOSED', url: 'javascript:alert(1)' }] }),
    )
    expect(out).not.toContain('javascript:')
    expect(out).toContain('>closed<')
  })
  it('leaves out what a pull request does not have', () => {
    const out = html(context({ labels: [], reviews: [], closing: [], body: '' }))
    for (const name of ['Labels', 'Reviewers', 'Closes']) expect(out).not.toContain(`<dt>${name}`)
    expect(out).toContain('No description provided.')
  })
  it('says so when GitHub did not answer', () => {
    expect(html(context({ available: false }))).toContain('GitHub did not send the details')
    expect(html(undefined)).toContain('skeleton')
  })
  it('drops a label color that is not a hex value', () => {
    expect(html(context({ labels: [{ name: 'x', color: '' }] }))).not.toContain('--label-color')
  })
})
