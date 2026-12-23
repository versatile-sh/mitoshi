import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { ShownPlaceProvider } from '../../app/route'
import { createStore } from '../../app/store'
import { AddSink, SinksTab } from './SinksTab'
import type { AlertingEdit, AlertingView, AlertSink } from './types'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const sink = (over: Partial<AlertSink>): AlertSink => ({
  id: 'browser-tests',
  kind: 'teams',
  target: 'prod-01.westeurope.logic.azure.com',
  on: ['broken_test', 'flaky_rate:20'],
  repos: [],
  url_env: 'MITOSHI_TEAMS_URL',
  url: { env: 'MITOSHI_TEAMS_URL' },
  summary: '',
  enabled: true,
  yaml: '',
  ...over,
})

const paste: AlertingEdit = { paste: true, variables: [] }

type Page = { mode?: 'local' | 'demo'; at?: string }

const viewOf = (over: Partial<AlertingView>): AlertingView => ({
  config_file: '',
  sampler: false,
  detectors: [],
  rules: [],
  external: [],
  sinks: [],
  ...over,
})

const render = (body: ReactNode, { mode = 'local', at = '' }: Page = {}): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode, repos: [] }}>
        <ShownPlaceProvider value={`/alerting/sinks${at}`}>{body}</ShownPlaceProvider>
      </ConfigProvider>
    </Provider>,
  )

const markup = (over: Partial<AlertingView>, page?: Page): string =>
  render(<SinksTab view={viewOf(over)} />, page)

const plain = (html: string): string => html.replace(/<[^>]+>/g, '').replaceAll('&#x27;', "'")

const text = (over: Partial<AlertingView>, page?: Page): string => plain(markup(over, page))

describe('SinksTab', () => {
  describe('when there is no sink yet', () => {
    it('says how to connect Slack to the end, in the words of the form beside it', () => {
      const out = text({ edit: paste })
      expect(out).toContain('paste its address here and send a test message')
      expect(out).toContain('Address of the incoming webhook')
      expect(out).toContain('Send a test message')
    })

    it('names the variable where addresses are not pasted', () => {
      const out = text({ edit: { paste: false, variables: ['MITOSHI_SINK_CHAT'] } })
      expect(out).toContain('in a variable that starts with MITOSHI_SINK_')
    })

    it('sends a person who may not add one to somebody who may', () => {
      const out = text({})
      expect(out).toContain('ask an administrator of this server')
      expect(out).toContain('Only an administrator of this server can change this.')
    })
  })

  describe('when a person may change sinks', () => {
    it('opens the form of the first one beside the list', () => {
      const html = markup({ sinks: [sink({}), sink({ id: 'other' })], edit: paste })
      expect(html).toContain('id="set-sink-url"')
      expect(html.match(/aria-current="(?:page|true)"/g)).toHaveLength(1)
      expect(plain(html)).toContain('No changes')
    })

    it('opens an empty form for a new one', () => {
      const out = text({ sinks: [sink({})], edit: paste }, { at: '?new=1' })
      expect(out).toContain('Save sink')
      expect(out).toContain('Paste the address of the incoming webhook')
    })

    it('only shows a sink that also names repositories they may not see', () => {
      const html = markup({ sinks: [sink({ repos: ['acme/shop'], repos_hidden: 2 })], edit: paste })
      expect(plain(html)).toContain('It names 2 repositories that you cannot see')
      expect(html).not.toContain('id="set-sink-url"')
    })
  })

  describe('when nothing can change', () => {
    it('shows the empty form of a new one without a way to save it', () => {
      const html = markup({ sinks: [sink({})], edit: paste }, { mode: 'demo', at: '?new=1' })
      expect(plain(html)).toContain('Address of the incoming webhook')
      expect(plain(html)).not.toContain('Save sink')
      expect(html.match(/aria-current="(?:page|true)"/g)).toBeNull()
    })

    it('says why once', () => {
      const out = text({ sinks: [sink({})], edit: paste }, { mode: 'demo' })
      expect(out.match(/The demo is read only/g)).toHaveLength(1)
    })

    it('says what a sink sends, where and about which repositories', () => {
      const out = text({ sinks: [sink({})] })
      expect(out).toContain('Microsoft Teams')
      expect(out).toContain('A browser test breaks')
      expect(out).toContain('The flaky rate goes above 20%')
      expect(out).toContain('prod-01.westeurope.logic.azure.com')
      expect(out).toContain('Every repository of this server')
      expect(text({ sinks: [sink({ repos: ['acme/shop', 'beta/*'] })] })).toContain('acme/shop and beta/*')
      expect(text({ sinks: [sink({ repos: ['acme/shop', 'beta/*'], repos_hidden: 2 })] })).toContain(
        'acme/shop, beta/* and 2 more',
      )
    })
  })

  it('says that nothing is delivered while the variable is empty', () => {
    const out = text({ sinks: [sink({ enabled: false, target: '' })] })
    expect(out).toContain('Nothing is delivered: variable MITOSHI_TEAMS_URL is not set.')
    expect(out).toContain('Not ready')
  })
})

describe('AddSink', () => {
  it('stays in its place for a person who may not add one, and says why', () => {
    const html = render(<AddSink view={viewOf({})} />)
    expect(html).toMatch(/<button[^>]*disabled=""/)
    expect(html).toContain('Only an administrator of this server can change this.')
    expect(render(<AddSink view={viewOf({ edit: paste })} />)).not.toContain('disabled')
  })
})
