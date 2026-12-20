import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { viewOfAttempt } from '../../api/live'
import { createStore } from '../../app/store'
import { attemptOptions } from './AttemptPicker'
import { href, parseRoute } from '../../app/route'
import { withTab } from './tabs'
import {
  baselineOf,
  liveAttempt,
  compareRoute,
  attemptRoute,
  attemptTitle,
  attemptTrigger,
  readRunAttempts,
} from './attempts'
import { RunHead } from './RunHead'
import { view } from './testViews'
import type { RunRoute } from './tabs'

const two = readRunAttempts({
  attempts: [
    {
      attempt: 1,
      status: 'completed',
      conclusion: 'success',
      created_at: '2026-12-20T00:00:00Z',
      actor: 'a',
    },
    { attempt: 2, status: 'in_progress', created_at: '2026-12-20T01:00:00Z' },
  ],
})

const head = (attempts = two.attempts, baseline?: number): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <RunHead
        attempts={attempts}
        baseline={baseline}
        onCompare={() => {}}
        view={view([])}
        onAttempt={() => {}}
      />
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
  const route: RunRoute = {
    name: 'run',
    repo: 'o/r',
    id: 9,
    attempt: 0,
    tab: 'jobs',
    job: 5,
    pane: 'logs',
    step: 2,
  }

  it('keeps the tab and drops job, step and pane when choosing an older attempt', () => {
    expect(attemptRoute(route, 1, 2, 'jobs')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      tab: 'jobs',
    })
  })

  it('goes to the open-ended attempt 0 for the newest', () => {
    expect(attemptRoute(route, 2, 2, 'summary').attempt).toBe(0)
  })
})

describe('RunHead attempts', () => {
  it('shows the plain text with one attempt', () => {
    const html = head(two.attempts.slice(0, 1))
    expect(html).not.toContain('Compare')
    expect(html).toContain('attempt 1')
    expect(html).not.toContain('attempt-trigger')
  })

  it('shows the picker with two attempts', () => {
    const html = head()
    expect(html).toContain('Compare')
    expect(html).toContain('attempt-trigger')
    expect(html).toContain('Attempt #1 of 2')
  })

  it('falls back to the plain text when the request failed', () => {
    expect(head([])).toContain('attempt 1')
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

describe('comparison links', () => {
  it('pins both sides, clears log focus and drops the baseline on exit', () => {
    const r = compareRoute(
      { name: 'run', repo: 'o/r', id: 42, attempt: 0, job: 9, line: 2, tab: 'jobs' },
      1,
      3,
    )
    expect(href(r)).toBe('#/run/o/r/42/3?tab=compare&vs=1')
    expect(parseRoute(href(r))).toEqual(r)
    expect(href(withTab(r, 'summary'))).toBe('#/run/o/r/42/3')
    expect(parseRoute('#/run/o/r/42/3?tab=compare&vs=-1')).not.toHaveProperty('vs')
    expect(parseRoute('#/run/o/r/42/3?tab=jobs&vs=1')).not.toHaveProperty('vs')
  })

  it('uses the nearest available neighbor and avoids self-comparison', () => {
    const history = readRunAttempts({
      attempts: [5, 3, 1].map((attempt) => ({ attempt, status: 'completed' })),
    }).attempts
    expect(baselineOf(history, 5)).toBe(3)
    expect(baselineOf(history, 3, 3)).toBe(1)
    expect(baselineOf(history, 1)).toBe(3)
    expect(baselineOf(history, 5, 1)).toBe(1)
    expect(baselineOf([], 1)).toBeUndefined()
  })

  it('streams the newer side even when the baseline is newer', () => {
    expect(liveAttempt(3, 1)).toBe(3)
    expect(liveAttempt(1, 3)).toBe(3)
    expect(liveAttempt(0, 1)).toBe(0)
    expect(liveAttempt(1)).toBe(1)
  })

  it('offers distinct baseline and target pickers while comparing', () => {
    const html = head(two.attempts, 2)
    expect(html).toContain('Baseline attempt')
    expect(html).toContain('Target attempt')
  })
})
