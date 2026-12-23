import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RunSource } from './read'
import { RepoReadings } from './RepoReadings'
import type { HookStatus, WebhooksDoc } from './webhooks'

beforeEach(() => vi.stubGlobal('location', { pathname: '/', search: '' }))
afterEach(() => vi.unstubAllGlobals())

const source = (repo: string, billedPerHour: number): RunSource => ({
  repo,
  source: 'polling',
  state: 'active',
  lastDelivery: null,
  pollIntervalS: 60,
  callsPerHour: billedPerHour,
  billedPerHour,
  conditionalPerHour: 0,
  cacheHitsPerHour: 0,
  rateLimitLow: false,
})

const drawn = (...sources: RunSource[]): string =>
  renderToStaticMarkup(<RepoReadings sources={sources} hooks={null} address="" />)

describe('the requests that the repositories spent', () => {
  it('are those of the last hour, for each repository and in all', () => {
    const out = drawn(source('acme/web', 40), source('acme/api', 1))
    expect(out).toContain('40 requests in the last hour')
    expect(out).toContain('1 request in the last hour')
    expect(out).toContain('2 repositories, 41 GitHub requests in the last hour.')
  })

  it('are none after a start', () => {
    expect(drawn(source('acme/web', 0))).toContain('1 repository, 0 GitHub requests in the last hour.')
  })
})

const hooked = (status: HookStatus, missingEvents: string[]): WebhooksDoc => ({
  configured: true,
  canManage: true,
  callbackUrl: 'https://m.example/api/webhook',
  totals: { accepted: 1, rejected: 0, mismatches: 0 },
  repos: [
    {
      repo: 'acme/web',
      status,
      lastDelivery: null,
      accepted: 1,
      rejected: 0,
      mismatches: 0,
      lastMismatchAt: null,
      pollIntervalS: null,
      missingEvents,
    },
  ],
})

const button = (hooks: WebhooksDoc): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <RepoReadings sources={[source('acme/web', 0)]} hooks={hooks} address="" />
    </Provider>,
  ).replace(/^.*<button/, '<button')

describe('the button of the events', () => {
  it('sets them up, checks them, or adds the ones that an earlier set-up left out', () => {
    expect(button(hooked('none', []))).toMatch(/aria-label="Set up the events of acme\/web".*Set up events/)
    expect(button(hooked('healthy', []))).toMatch(/aria-label="Check the events of acme\/web".*Check events/)
    expect(button(hooked('healthy', ['pull_request_review']))).toMatch(
      /aria-label="Add the missing events of acme\/web".*Add events/,
    )
  })
})
