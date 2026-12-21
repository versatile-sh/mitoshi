import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { Evidence, openingAttempt, TestDetail } from './TestDetail'
import { attempt, e2eRun, e2eTest, media } from './testData'
import type { E2EAttempt, E2ERun } from './types'

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  useHash: () => '',
}))

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { hash: '', search: '' })

const failed = e2eTest({ id: 'f1', outcome: 'failed', failure: 'new', title_path: ['Checkout', 'pays'] })
const other = e2eTest({ id: 'f2', outcome: 'failed', failure: 'known' })

const draw = (canRead: boolean, test = failed): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <TestDetail
        run={{ repo: 'o/r', id: 9, attempt: 1 }}
        report={e2eRun({ tests: [failed, other, e2eTest({ id: 'ok' })] })}
        test={test}
        canRead={canRead}
        retry={undefined}
        back="#/back"
        link={(id) => `#/test/${id}`}
        onAttempt={() => {}}
      />
    </Provider>,
  )

const panels = (attempts: E2EAttempt[], report: Partial<E2ERun> = {}, test = failed): string[] => {
  const out = renderToStaticMarkup(
    <Provider store={createStore()}>
      <Evidence
        run={{ repo: 'o/r', id: 9, attempt: 1 }}
        report={e2eRun(report)}
        test={test}
        attempts={attempts}
        specMedia={[]}
        at={0}
        onAttempt={() => {}}
      />
    </Provider>,
  )
  return [...out.matchAll(/<div class="fill-grid e2e-row">|<section id="(e2e-[a-z]+)"/g)].map(
    (m) => m[1] ?? 'row',
  )
}

const errors = [{ message: 'got 2', stack: '', snippet: '', file: 'a.spec.ts', line: 3 }]

describe('openingAttempt', () => {
  it('is the last failure, where the evidence is', () => {
    const all = [
      attempt({ status: 'failed' }),
      attempt({ status: 'timed_out' }),
      attempt({ status: 'passed' }),
    ]
    expect(openingAttempt(all)).toBe(1)
  })

  it('is the last attempt when none failed, and the first place when there is none', () => {
    expect(openingAttempt([attempt(), attempt()])).toBe(1)
    expect(openingAttempt([])).toBe(0)
  })
})

describe('the head of an open test', () => {
  it('names the test and its result, and links to the list and to its history', () => {
    const out = draw(true)
    expect(out).toContain('>pays</h2>')
    expect(out).toContain('href="#/back"')
    expect(out).toContain('href="#/e2e/o/r/test/f1"')
  })

  it('counts its place among the failures and tells the keys that step through them', () => {
    const out = draw(true)
    expect(out).toContain('Failure 1 of 2')
    expect(out).toMatch(/aria-keyshortcuts="k"[^>]*disabled|disabled[^>]*aria-keyshortcuts="k"/)
    expect(out).toContain('aria-keyshortcuts="j"')
  })
})

describe('the panels of an attempt', () => {
  it('put the error beside what the browser showed, then the steps beside the details', () => {
    expect(panels([attempt({ status: 'failed', errors, media: [media()] })])).toEqual([
      'row',
      'e2e-error',
      'e2e-media',
      'row',
      'e2e-steps',
      'e2e-facts',
    ])
  })

  it('put the details beside the error when the report can not carry media', () => {
    expect(
      panels([attempt({ status: 'failed', errors })], { limited: true, unavailable: ['media'] }),
    ).toEqual(['row', 'e2e-error', 'e2e-facts', 'row', 'e2e-steps'])
  })

  it('are one row for a pass that kept nothing', () => {
    expect(panels([attempt()])).toEqual(['row', 'e2e-steps', 'e2e-facts'])
  })

  it('are one panel for a test that never ran', () => {
    expect(panels([], {}, e2eTest({ outcome: 'not_run' }))).toEqual(['row', 'e2e-facts'])
  })
})

describe('without the permission to read the evidence', () => {
  it('says which permission is missing and asks the server for nothing', () => {
    const out = draw(false)
    expect(out).toContain('need the export permission')
    expect(out).not.toContain('Loading attempts')
  })
})
