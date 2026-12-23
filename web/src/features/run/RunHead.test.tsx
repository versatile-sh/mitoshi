import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { Run } from '../../model/types'
import { RunHead } from './RunHead'
import { job, view } from './testViews'

vi.mock('../actions/RunActions', () => ({ RunActions: () => <button type="button">Run again</button> }))
vi.mock('../follow/FollowButton', () => ({ FollowButton: () => <button type="button">Follow</button> }))
vi.mock('../extensions/ExtensionLinks', () => ({ ExtensionLinks: () => null }))
vi.mock('./CopyForAI', () => ({ CopyForAI: () => null }))

const TITLE = 'fix: Playwright and Jest false passes and failures (patches 38 to 50)'

const render = (over: Partial<Run> = {}): string => {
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
      attempts={[]}
      baseline={undefined}
      onCompare={() => {}}
      onAttempt={() => {}}
    />,
  )
}

describe('RunHead', () => {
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
    const at = [
      'ci #1117',
      'fix/674-playwright-jest-batch',
      '86271be',
      'Follow',
      'Run again',
    ].map((text) => html.indexOf(text))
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
})
