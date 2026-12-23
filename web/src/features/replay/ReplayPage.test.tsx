import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import third from '../../../public/demo/run/e2e/replay/44db60526874461f2d9192e519062157.json'
import type { TestsFocus } from '../../app/route'
import { createStore } from '../../app/store'
import { attempt, e2eRun, e2eTest, media } from '../e2e/testData'
import type { E2EAttempt } from '../e2e/types'
import { readReplay } from './read'
import { ReplayPage } from './ReplayPage'

const answers = vi.hoisted(() => ({
  canRead: true,
  known: true,
  attempts: [] as unknown[],
  replay: {} as Record<string, unknown>,
  asked: [] as string[],
}))

vi.mock('../e2e/e2eApi', async (original) => ({
  ...(await original<typeof import('../e2e/e2eApi')>()),
  useE2EReport: () => ({
    currentData: {
      runs: [e2eRun({ tests: answers.known ? [e2eTest({ id: 'ab12', outcome: 'failed' })] : [] })],
      can_read_detail: answers.canRead,
    },
    reading: false,
    isError: false,
  }),
  useE2ETest: (_: unknown, skip: boolean) => ({
    currentData: skip ? undefined : { attempts: answers.attempts },
    reading: false,
    isError: false,
  }),
}))

vi.mock('./replayApi', async (original) => ({
  ...(await original<typeof import('./replayApi')>()),
  useReplay: (key: { media: string }, skip: boolean) => {
    if (!skip) answers.asked.push(key.media)
    return { reading: false, ...(skip ? {} : answers.replay) }
  },
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const recorded = (id: string, over: Partial<E2EAttempt> = {}): E2EAttempt =>
  attempt({ status: 'failed', media: [media({ id, kind: 'trace', name: 'trace', replay: true })], ...over })

const draw = (tests: TestsFocus = {}): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ReplayPage
        route={{
          name: 'run',
          repo: 'o/r',
          id: 9,
          attempt: 1,
          tab: 'tests',
          tests: { test: 'ab12', replay: { step: 0 }, ...tests },
        }}
      />
    </Provider>,
  )

const problem = (code: string, detail = '') => ({
  error: { status: 400, data: { code, detail, title: code } },
})

beforeEach(() => {
  Object.assign(answers, {
    canRead: true,
    known: true,
    attempts: [recorded('m1'), recorded('m2')],
    replay: { currentData: readReplay(third) },
    asked: [],
  })
})

describe('the page of a replay', () => {
  it('shows the last attempt that was recorded, and the one the address names', () => {
    draw()
    draw({ retry: 0 })
    expect(answers.asked).toEqual(['m2', 'm1'])
  })

  it('leads back to the test at the attempt on screen', () => {
    expect(draw({ outcome: ['failed'] })).toContain(
      'href="/run/o/r/9/1?tab=tests&amp;outcome=failed&amp;test=ab12&amp;retry=1"',
    )
  })

  it('compares only with an attempt that has a recording', () => {
    expect(draw()).toContain('Compare with another attempt')
    answers.attempts = [attempt({ status: 'failed' }), recorded('m2')]
    expect(draw()).not.toContain('Compare with another attempt')
    answers.asked = []
    expect(draw({ replay: { step: 0, against: 0 } })).not.toContain('Differences')
    expect(answers.asked).toEqual(['m2'])
  })

  it('says so when an attempt was not recorded or its file is gone, and asks for nothing', () => {
    answers.attempts = [attempt({ status: 'failed' }), recorded('m2')]
    expect(draw({ retry: 0 })).toContain('This attempt has no recording')
    answers.attempts = [
      recorded('m1', {
        media: [media({ id: 'm1', kind: 'trace', replay: true, available: false, reason: 'expired' })],
      }),
    ]
    expect(draw()).toContain('The recording cannot be shown')
    expect(answers.asked).toEqual([])
  })

  it('offers the file and its command when the server cannot read it', () => {
    answers.replay = problem('unsupported', 'trace version 11 is not known')
    const out = draw()
    expect(out).toContain('Trace version 11 is not known.')
    expect(out).toContain('Download')
    expect(out).toContain('npx playwright show-trace trace.zip')
  })

  it('offers no download of a file that GitHub deleted', () => {
    answers.replay = problem('expired')
    expect(draw()).toContain('GitHub has deleted this recording')
    expect(draw()).not.toContain('Download')
  })

  it('lets a person try again after a failure that may pass', () => {
    answers.replay = problem('upstream', 'GitHub answered 502')
    expect(draw()).toMatch(/Try again|Retry/)
  })

  it('says which permission is missing, and that a test is not in the run', () => {
    answers.canRead = false
    expect(draw()).toContain('need the export permission')
    Object.assign(answers, { canRead: true, known: false })
    expect(draw()).toContain('This test is not in this run')
    expect(answers.asked).toEqual([])
  })
})
