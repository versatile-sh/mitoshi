import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type { Run } from '../../model/types'
import type { RunActionsProps } from '../actions/RunActions'
import type { Attempt } from './attempts'
import { RunHead } from './RunHead'
import { job, view } from './testViews'

const screen = vi.hoisted(() => ({ phone: false }))

vi.mock('../../lib/media', () => ({
  useMedia: (query: string) => screen.phone && query.includes('max-width'),
}))
vi.mock('../actions/RunActions', () => ({
  RunActions: ({ view: counted, more }: RunActionsProps) => (
    <>
      <button type="button" data-counts={counted !== undefined}>
        Run again
      </button>
      <menu>{more?.(() => {})}</menu>
    </>
  ),
}))
vi.mock('../follow/FollowButton', () => ({ FollowButton: () => <button type="button">Follow</button> }))
vi.mock('../extensions/ExtensionLinks', () => ({
  ExtensionLinks: () => <a>Service logs</a>,
  ExtensionItems: () => <li>Service logs</li>,
}))
vi.mock('./CopyForAI', () => ({ CopyForAI: () => null }))

const TITLE = 'fix: Playwright and Jest false passes and failures (patches 38 to 50)'

const render = (over: Partial<Run> = {}, attempts: Attempt[] = []): string => {
  const v = view([job({ id: 1, conclusion: 'success' })], 'completed')
  const run = {
    ...v.run,
    workflow: 'ci',
    number: 1117,
    title: TITLE,
    branch: 'fix/674-playwright-jest-batch',
    sha: '86271be0c1d2',
    url: 'https://github.com/o/r/actions/runs/1',
    ...over,
  }
  return renderToStaticMarkup(
    <RunHead
      view={{ ...v, run }}
      attempts={attempts}
      baseline={undefined}
      onCompare={() => {}}
      onAttempt={() => {}}
    />,
  )
}

beforeEach(() => {
  screen.phone = false
})

describe('RunHead', () => {
  it('has the links of extensions beside its buttons, and in the menu on a phone', () => {
    expect(render()).toContain('<menu></menu><a>Service logs</a>')
    screen.phone = true
    expect(render()).toContain('<menu><li>Service logs</li></menu>')
    expect(render()).not.toContain('<a>Service logs</a>')
  })

  it('has the whole title once, for a phone to show in lines of its own', () => {
    expect(render()).toContain(`<h1 class="head-name">${TITLE}</h1>`)
    expect(render().match(/<h1/g)).toHaveLength(1)
  })

  it('leaves the state to the sign before the name and the line under the head', () => {
    expect(render({ conclusion: 'failure' })).not.toMatch(/Failed/)
    expect(render({ status: 'in_progress' })).not.toMatch(/Running|>\s*\d+%/)
  })

  it('says where the run comes from, then what can be done with it', () => {
    const html = render({ conclusion: 'failure' })
    const at = ['ci #1117', 'fix/674-playwright-jest-batch', '86271be', 'Follow', 'Run again'].map((text) =>
      html.indexOf(text),
    )
    expect(at).toEqual(at.toSorted((a, b) => a - b))
    expect(at[0]).toBeGreaterThan(0)
  })

  it('shows how far a run that is still going has come, and nothing of it once the run ended', () => {
    expect(render({ status: 'in_progress' })).toMatch(/role="progressbar"[^>]*aria-label="Run \d+% done"/)
    expect(render()).not.toContain('progressbar')
  })

  it('does not say the workflow again when the run has no title and is named after it', () => {
    expect(render({ title: '' })).toContain('<h1 class="head-name">ci #1117</h1>')
    expect(render({ title: '' })).not.toContain('run-fact')
  })

  it('lets a question count the jobs on screen only when they are those of the newest attempt', () => {
    const attempt = (n: number): Attempt => ({
      attempt: n,
      status: 'completed',
      conclusion: 'failure',
      created_at: '',
      started_at: '',
      actor: '',
    })
    expect(render()).toContain('data-counts="true"')
    expect(render({ attempt: 2 }, [attempt(2), attempt(1)])).toContain('data-counts="true"')
    expect(render({ attempt: 1 }, [attempt(2), attempt(1)])).toContain('data-counts="false"')
  })
})
