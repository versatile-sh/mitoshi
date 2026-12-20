import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { viewOfAttempt } from '../../api/live'
import { createStore } from '../../app/store'
import { attemptOptions } from './AttemptPicker'
import { attemptRoute, attemptTitle, attemptTrigger, readRunAttempts } from './attempts'
import { RunHead } from './RunHead'
import { view } from './testViews'
import type { RunRoute } from './tabs'

const hoisted = vi.hoisted(() => ({ data: undefined as unknown }))

vi.mock('../../api/api', async (original) => ({
  ...(await original<typeof import('../../api/api')>()),
  useRunAttemptsQuery: () => ({ data: hoisted.data }),
}))

const two = readRunAttempts({
  attempts: [
    { attempt: 1, status: 'completed', conclusion: 'success', created_at: '2026-12-20T00:00:00Z', actor: 'a' },
    { attempt: 2, status: 'in_progress', created_at: '2026-12-20T01:00:00Z' },
  ],
})

const head = (): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <RunHead view={view([])} onAttempt={() => {}} />
    </Provider>,
  )

describe('readRunAttempts', () => {
  it('drops malformed and duplicate rows and sorts newest first', () => {
    const r = readRunAttempts({
      attempts: [
        { attempt: 1, status: 'completed', conclusion: 'success' },
        { attempt: 'x', status: 'completed' },
        { attempt: 2, status: 'bogus' },
        null,
        { attempt: 3, status: 'queued', conclusion: 'weird' },
        { attempt: 1, status: 'queued' },
      ],
    })
    expect(r.attempts.map((a) => a.attempt)).toEqual([3, 1])
    expect(r.attempts[0]?.conclusion).toBe('')
  })

  it('is empty for anything that is not a list', () => {
    expect(readRunAttempts(null).attempts).toEqual([])
    expect(readRunAttempts({ attempts: 4 }).attempts).toEqual([])
  })
})

describe('attempt labels', () => {
  it('names the trigger Latest on the newest attempt and Attempt k of N otherwise', () => {
    expect(attemptTrigger(2, 2)).toBe('Latest #2')
    expect(attemptTrigger(1, 2)).toBe('Attempt #1 of 2')
  })

  it('lists options newest first with the Latest title on the first', () => {
    const o = attemptOptions(two.attempts, 2)
    expect(o.map((x) => x.text)).toEqual(['Latest attempt #2', 'Attempt #1'])
    expect(o.map((x) => x.value)).toEqual(['2', '1'])
    expect(attemptTitle(1, 2)).toBe('Attempt #1')
  })
})

describe('attemptRoute', () => {
  const route: RunRoute = { name: 'run', repo: 'o/r', id: 9, attempt: 0, tab: 'jobs', job: 5, pane: 'logs', step: 2 }

  it('keeps the tab and drops job, step and pane when choosing an older attempt', () => {
    expect(attemptRoute(route, 1, 2, 'jobs')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 1, tab: 'jobs' })
  })

  it('goes to the open-ended attempt 0 for the newest', () => {
    expect(attemptRoute(route, 2, 2, 'summary').attempt).toBe(0)
  })
})

describe('RunHead attempts', () => {
  it('shows the plain text with one attempt', () => {
    hoisted.data = { attempts: [two.attempts[0]] }
    const html = head()
    expect(html).toContain('attempt 1')
    expect(html).not.toContain('attempt-trigger')
  })

  it('shows the picker with two attempts', () => {
    hoisted.data = two
    const html = head()
    expect(html).toContain('attempt-trigger')
    expect(html).toContain('Attempt #1 of 2')
  })

  it('falls back to the plain text when the request failed', () => {
    hoisted.data = undefined
    expect(head()).toContain('attempt 1')
  })
})

describe('viewOfAttempt', () => {
  it('follows the latest view when the page shows attempt 0', () => {
    expect(viewOfAttempt({ run: { attempt: 2 } }, 0)).toBe(true)
  })

  it('drops a streamed view of another attempt so an earlier attempt stays shown', () => {
    expect(viewOfAttempt({ run: { attempt: 2 } }, 1)).toBe(false)
    expect(viewOfAttempt({ run: { attempt: 1 } }, 1)).toBe(true)
  })
})
