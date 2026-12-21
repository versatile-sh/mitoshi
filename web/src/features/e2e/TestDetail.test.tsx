import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { Evidence } from './Evidence'
import { openingAttempt, TestDetail } from './TestDetail'
import { attempt, e2eRun, e2eStep, e2eTest, media } from './testData'
import type { E2EAttempt, E2EMedia, E2ERun } from './types'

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

type Drawn = { report?: Partial<E2ERun>; test?: typeof failed; specMedia?: E2EMedia[] }

const evidence = (attempts: E2EAttempt[], { report, test = failed, specMedia = [] }: Drawn = {}): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <Evidence
        run={{ repo: 'o/r', id: 9, attempt: 1 }}
        report={e2eRun(report)}
        test={test}
        attempts={attempts}
        specMedia={specMedia}
        at={0}
        onAttempt={() => {}}
      />
    </Provider>,
  )

const panels = (attempts: E2EAttempt[], drawn?: Drawn): string[] =>
  [...evidence(attempts, drawn).matchAll(/<div class="e2e-side">|<section id="(e2e-[a-z]+)"/g)].map(
    (m) => m[1] ?? 'column',
  )

const errors = [{ message: 'got 2', stack: '', snippet: '', file: 'a.spec.ts', line: 3 }]
const long = [{ ...errors[0]!, message: Array.from({ length: 50 }, (_, i) => `line ${i}`).join('\n') }]
const steps = [e2eStep('Open')]
const bare = { unavailable: ['steps', 'media'] }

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

  it('offers a prompt for an AI agent only for a test that failed or is flaky', () => {
    expect(draw(true)).toMatch(/aria-label="Copy this test for AI"/)
    expect(draw(true, e2eTest({ outcome: 'flaky' }))).toContain('Copy for AI')
    expect(draw(true, e2eTest({ outcome: 'skipped' }))).not.toContain('Copy for AI')
  })

  it('counts its place among the failures and tells the keys that step through them', () => {
    const out = draw(true)
    expect(out).toContain('Failure 1 of 2')
    expect(out).toMatch(/aria-keyshortcuts="k"[^>]*disabled|disabled[^>]*aria-keyshortcuts="k"/)
    expect(out).toContain('aria-keyshortcuts="j"')
  })
})

describe('the panels of an attempt', () => {
  it('put the error over the steps, beside what the browser showed over the details', () => {
    expect(panels([attempt({ status: 'failed', errors, steps, media: [media()] })])).toEqual([
      'column',
      'e2e-error',
      'e2e-steps',
      'column',
      'e2e-media',
      'e2e-facts',
    ])
  })

  it('have no steps panel when the attempt has none, and the pictures come beside the error', () => {
    expect(panels([attempt({ status: 'failed', errors, media: [media()] })], { report: bare })).toEqual([
      'column',
      'e2e-error',
      'e2e-facts',
      'column',
      'e2e-media',
    ])
  })

  it('give a long error, or one without pictures, the whole width', () => {
    expect(panels([attempt({ status: 'failed', errors: long, steps, media: [media()] })])).toEqual([
      'e2e-error',
      'column',
      'e2e-steps',
      'column',
      'e2e-media',
      'e2e-facts',
    ])
    expect(panels([attempt({ status: 'failed', errors })], { report: bare })).toEqual([
      'e2e-error',
      'e2e-facts',
    ])
  })

  it('are the details alone for a pass that kept nothing', () => {
    expect(panels([attempt()])).toEqual(['e2e-facts'])
  })

  it('say why a test never ran, beside the video of its spec', () => {
    const test = e2eTest({ outcome: 'not_run' })
    expect(panels([], { test })).toEqual(['e2e-facts'])
    expect(panels([attempt({ status: 'skipped' })], { test, specMedia: [media()] })).toEqual([
      'e2e-facts',
      'e2e-media',
    ])
    expect(evidence([], { test })).toContain('planned but never ran')
  })
})

const keys = (out: string): string[] =>
  [...out.matchAll(/<dt[^>]*><span[^>]*>(.*?)<\/span>/g)].map((m) => m[1] ?? '')

describe('the details of an attempt', () => {
  it('leave out the facts that no attempt has', () => {
    const out = evidence([attempt({ started_at: null, duration_ms: null, worker: null })])
    expect(keys(out)).toEqual(['Spec', 'Project', 'Time, all attempts'])
    expect(out).toContain('Playwright does not report the start, time or worker of an attempt.')
  })

  it('mark a fact that only another attempt has', () => {
    const out = evidence([attempt({ worker: null }), attempt({ worker: 3 })])
    expect(keys(out)).toEqual(['Spec', 'Project', 'Started', 'Time', 'Worker'])
    expect(out.match(/>n\/a</g)).toHaveLength(1)
  })

  it('call a trace by its kind and give the command for the file as it is saved', () => {
    const out = evidence([attempt({ media: [media({ kind: 'trace', name: 'trace', inline: false })] })])
    expect(out).toContain('npx playwright show-trace trace.zip')
    expect(out).toMatch(/e2e-file-head"><span class="clip">Trace<\/span>/)
  })
})

describe('without the permission to read the evidence', () => {
  it('says which permission is missing and asks the server for nothing', () => {
    const out = draw(false)
    expect(out).toContain('need the export permission')
    expect(out).not.toContain('Loading attempts')
    expect(out).not.toContain('Copy for AI')
  })
})
