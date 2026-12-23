import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import type { AppConfig, RunView } from '../../model/types'
import { Moving, useSeconds } from './Moving'
import { job, view } from './testViews'

const going = { ...view([job({ id: 1 })], 'in_progress'), at: '2026-12-18T10:00:00Z' }

const said = (mode: AppConfig['mode'], what: ReactNode): number =>
  Number(renderToStaticMarkup(<ConfigProvider value={{ mode, repos: [] }}>{what}</ConfigProvider>))

const seconds = (mode: AppConfig['mode'], of: RunView | null, pace = 1): number =>
  said(
    mode,
    <Moving view={of} pace={pace}>
      {(d) => d}
    </Moving>,
  )

const Once = ({ of }: { of: RunView }) => useSeconds(of)()

beforeEach(() => {
  vi.useFakeTimers({ now: Date.parse('2026-12-18T10:00:17Z') })
})

afterEach(() => {
  vi.useRealTimers()
})

describe('the moving part of a run page', () => {
  it('counts the seconds since the report while the run goes, in steps of its pace', () => {
    expect(seconds('server', going)).toBe(17)
    expect(seconds('server', going, 5)).toBe(15)
  })

  it('rests without a run and once the run ended', () => {
    expect(seconds('server', null)).toBe(0)
    expect(seconds('server', { ...going, run: { ...going.run, status: 'completed' } })).toBe(0)
  })

  it('stands still for a run of the sample data, which is as old as the sample', () => {
    expect(seconds('demo', going)).toBe(0)
  })

  it('agrees with what is said once beside it, such as a tooltip', () => {
    for (const mode of ['server', 'demo'] as const)
      expect(said(mode, <Once of={going} />)).toBe(seconds(mode, going))
  })
})
