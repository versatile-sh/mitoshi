import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { FlakyShares } from './FlakyShares'
import type { FlakyTest } from './types'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.mock('../../lib/externalStore', async (original) => ({
  ...(await original<typeof import('../../lib/externalStore')>()),
  useExternalStore: <T,>(store: { get: () => T }) => store.get(),
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const test = (name: string, flip_rate: number, quarantined = false): FlakyTest => ({
  repo: 'o/r',
  workflow: 'ci',
  suite: 's',
  name,
  runs: 4,
  shas: 4,
  flips: 1,
  flip_rate,
  last_seen: '',
  last_flip: '',
  quarantined,
})

const html = (node: React.ReactNode): string =>
  renderToStaticMarkup(<Provider store={createStore()}>{node}</Provider>)

describe('FlakyShares', () => {
  it('labels the donut by flip-rate band and the bar by quarantine state', () => {
    const out = html(
      <FlakyShares report={{ tests: [test('a', 0.6), test('b', 0.1, true)], quarantined: [] }} />,
    )
    expect(out).toContain('Flaky tests by flip rate: Flips on half the commits or more 1 tests (50%)')
    expect(out).toContain('Flaky tests by quarantine state: Active 1 (50%), Quarantined 1 (50%)')
  })

  it('renders nothing when no test is flaky', () => {
    expect(html(<FlakyShares report={{ tests: [], quarantined: [] }} />)).toBe('')
  })
})
