import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { BrowserFailures } from './BrowserFailures'
import { e2eRun } from './testData'
import type { E2ERun } from './types'

const answer = vi.hoisted(() => ({ runs: undefined as unknown[] | undefined }))

vi.mock('./e2eApi', () => ({
  useE2EReport: () => ({ currentData: answer.runs && { runs: answer.runs }, reading: false }),
}))

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  useHash: () => '',
}))

vi.stubGlobal('location', { hash: '', search: '' })

const run = { repo: 'o/r', id: 9, attempt: 1 }

const tool = (framework: E2ERun['framework'], failed: number, over: Partial<E2ERun['totals']> = {}): E2ERun =>
  e2eRun({
    framework,
    totals: { tests: 8, passed: 8 - failed, failed, flaky: 0, skipped: 0, not_run: 0, ...over },
  })

const list = (): string => renderToStaticMarkup(<BrowserFailures run={run} />)

describe('the browser tests on the Failures tab', () => {
  beforeEach(() => {
    answer.runs = undefined
  })

  it('adds every failed test up and leads to the causes of each tool, the worst first', () => {
    answer.runs = [tool('cypress', 3, { flaky: 1 }), tool('playwright', 4)]
    const out = list()
    expect(out).toContain('7 browser tests failed')
    expect(out).toContain('3 failed, 1 flaky of 8 tests')
    expect(out.indexOf('Playwright')).toBeLessThan(out.indexOf('Cypress'))
    expect(out).toContain('href="#/run/o/r/9/1?tab=tests&amp;tool=cypress"')
  })

  it('leaves out a tool whose tests passed', () => {
    answer.runs = [tool('cypress', 1), tool('playwright', 0)]
    expect(list()).toContain('1 browser test failed')
    expect(list()).not.toContain('Playwright')
  })

  it.each([
    ['the report is not read yet', undefined],
    ['the run has no browser test', []],
    ['every browser test passed', [tool('cypress', 0)]],
  ])('says nothing when %s', (_, runs) => {
    answer.runs = runs
    expect(list()).toBe('')
  })
})
