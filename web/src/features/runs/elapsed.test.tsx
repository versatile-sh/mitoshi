import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import type { AppConfig } from '../../model/types'
import { elapsedAt, useElapsed, type Timed } from './elapsed'
import { Took } from './Took'

const run = { status: 'in_progress', duration_s: 90, created_at: '2026-12-18T10:00:00Z' } as const

const Seconds = (timed: Timed) => useElapsed(timed)

const seconds = (mode: AppConfig['mode'], timed: Parameters<typeof useElapsed>[0]): number =>
  Number(
    renderToStaticMarkup(
      <ConfigProvider value={{ mode, repos: [] }}>
        <Seconds {...timed} />
      </ConfigProvider>,
    ),
  )

const text = (of: Timed): string =>
  renderToStaticMarkup(
    <ConfigProvider value={{ mode: 'server', repos: [] }}>
      <Took of={of} />
    </ConfigProvider>,
  )

beforeEach(() => {
  vi.useFakeTimers({ now: Date.parse('2026-12-18T10:05:00Z') })
})

afterEach(() => {
  vi.useRealTimers()
})

describe('how long a run has taken', () => {
  it('counts on from its start while it goes', () => {
    expect(seconds('server', run)).toBe(300)
  })

  it('is its own time once it ended', () => {
    expect(seconds('server', { ...run, status: 'completed' })).toBe(90)
  })

  it('stands still for a run of the sample data, which is as old as the sample', () => {
    expect(seconds('demo', run)).toBe(90)
  })

  it('counts a later attempt from its own start, not from the first one', () => {
    expect(seconds('server', { ...run, started_at: '2026-12-18T10:04:00Z' })).toBe(90)
    expect(seconds('server', { ...run, duration_s: 0, started_at: '2026-12-18T10:04:00Z' })).toBe(60)
  })

  it('is what the server said for a job that did not start', () => {
    expect(elapsedAt({ status: 'queued', duration_s: 0 }, Date.now())).toBe(0)
    expect(elapsedAt({ status: 'queued', duration_s: 0, started_at: null }, Date.now())).toBe(0)
  })
})

describe('Took', () => {
  it('says the time so far, and a dash for what took none', () => {
    expect(text(run)).toBe('5m 00s')
    expect(text({ status: 'queued', duration_s: 0 })).toBe('–')
  })
})
