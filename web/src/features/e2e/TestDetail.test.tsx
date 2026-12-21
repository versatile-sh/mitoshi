import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { openingAttempt, TestDetail } from './TestDetail'
import { attempt, e2eRun, e2eTest } from './testData'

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

describe('without the permission to read the evidence', () => {
  it('says which permission is missing and asks the server for nothing', () => {
    const out = draw(false)
    expect(out).toContain('need the export permission')
    expect(out).not.toContain('Loading attempts')
  })
})
