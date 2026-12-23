import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { ShownPlaceProvider } from '../../app/route'
import { createStore } from '../../app/store'
import type { Threshold } from '../settings/model'
import { AddRule, RulesTab } from './RulesTab'
import type { AlertDetector, AlertingEdit, AlertingView, AlertRule } from './types'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const ratio: Threshold = {
  key: 'ratio',
  label: 'Slowest shard against the average',
  help: '',
  unit: 'x',
  value: 1.5,
  default: 1.25,
  low: 1.05,
  high: 3,
  idle: false,
  min: 1,
  max: 1000,
  minOpen: false,
  integer: false,
  custom: true,
}

const detector = (over: Partial<AlertDetector>): AlertDetector => ({
  id: 'PAR001',
  category: 'sharding',
  title: 'Shard imbalance',
  summary: 'Flags parallel shards where one job runs far longer.',
  describes: false,
  fixed: '',
  needs: [],
  state: 'active',
  enabled: true,
  thresholds: [ratio],
  yaml: '',
  disable_yaml: '',
  ...over,
})

const own: AlertRule = {
  id: 'ORG001',
  title: 'Docker build without a cache',
  severity: 'medium',
  action: 'Use cache-from',
  scope: 'step',
  when: ['step_name: docker build'],
  enabled: true,
  rule: {
    id: 'ORG001',
    title: 'Docker build without a cache',
    severity: 'medium',
    action: 'Use cache-from',
    when: { step_name: 'docker build', duration_s: '>120' },
  },
  yaml: 'rules:',
}

const edit: AlertingEdit = { paste: true, variables: [] }

const viewOf = (over: Partial<AlertingView>): AlertingView => ({
  config_file: '',
  sampler: false,
  detectors: [detector({})],
  rules: [own],
  external: [],
  sinks: [],
  ...over,
})

type Page = { mode?: 'local' | 'demo'; at?: string }

const render = (body: ReactNode, { mode = 'local', at = '' }: Page = {}): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode, repos: [] }}>
        <ShownPlaceProvider value={`/alerting/rules${at}`}>{body}</ShownPlaceProvider>
      </ConfigProvider>
    </Provider>,
  )

const markup = (over: Partial<AlertingView>, page?: Page): string =>
  render(<RulesTab view={viewOf(over)} />, page)

const plain = (html: string): string => html.replace(/<[^>]+>/g, '')

const text = (over: Partial<AlertingView>, page?: Page): string => plain(markup(over, page))

const switches = (html: string): string[] =>
  [...html.matchAll(/<input[^>]*role="switch"[^>]*>/g)].map((m) => m[0])

describe('RulesTab', () => {
  it('has a switch for everything that raises a finding, and says how many are on', () => {
    const html = markup({ detectors: [detector({}), detector({ id: 'PAR002', enabled: false })], edit })
    expect(switches(html)).toHaveLength(3)
    expect(plain(html)).toContain('2 of 3 on')
  })

  it('says what a rule of your own is for while there is none', () => {
    expect(text({ rules: [], edit })).toContain(
      'None yet. A rule of your own flags a job or a step by its name',
    )
  })

  describe('when the address asks for a new rule and nothing can change', () => {
    it('shows the empty form with its reason, and no way to save it', () => {
      const html = markup({ edit }, { mode: 'demo', at: '?new=1' })
      expect(html).toContain('id="set-rule-title"')
      expect(html).not.toContain('Docker build without a cache</h2>')
      expect(plain(html)).not.toContain('Save rule')
      expect(plain(html).match(/The demo is read only/g)).toHaveLength(1)
      expect(html.match(/aria-current="(?:page|true)"/g)).toBeNull()
    })
  })

  describe('when a person may change rules', () => {
    it('opens the form of the first rule beside the list', () => {
      const html = markup({ edit })
      expect(html).toContain('id="set-rule-title"')
      expect(html.match(/aria-current="(?:page|true)"/g)).toHaveLength(1)
      expect(plain(html)).toContain('No changes')
    })

    it('opens an empty form for a new one, with an id that is free', () => {
      const html = markup({ rules: [{ ...own, id: 'RULE001' }], edit }, { at: '?new=1' })
      expect(html).toContain('value="RULE002"')
      expect(plain(html)).toContain('Set a condition to see what it would have flagged')
      expect(plain(html)).toContain('Give the rule a name')
    })

    it('changes the numbers of a detector where it is', () => {
      const html = markup({ edit }, { at: '?open=PAR001' })
      expect(html).toContain('value="1.5"')
      expect(plain(html)).toContain('Default 1.25, usual 1.05 to 3')
      expect(plain(html)).toContain('Use the default')
    })

    it('says what a detector without a number goes by, in the words of the server', () => {
      const chain = detector({ thresholds: [], fixed: 'Every run has such a chain.' })
      const out = text({ detectors: [chain], edit }, { at: '?open=PAR001' })
      expect(out).toContain('There is nothing to set. Every run has such a chain.')
    })
  })

  describe('when nothing can change', () => {
    it('says why once and turns no switch', () => {
      const html = markup({ edit }, { mode: 'demo' })
      expect(plain(html).match(/The demo is read only/g)).toHaveLength(1)
      expect(switches(html).filter((s) => s.includes('disabled=""'))).toHaveLength(2)
    })

    it('says in words when a rule is raised', () => {
      const out = text({})
      expect(out).toContain('For a step of which all of this holds.')
      expect(out).toContain('above 120 seconds')
      expect(out).toContain('Only an administrator of this server can change this.')
    })

    it('shows the numbers of a detector as facts', () => {
      const html = markup({}, { at: '?open=PAR001' })
      expect(html).not.toContain('value="1.5"')
      expect(plain(html)).toContain('Changed. Default 1.25')
    })
  })

  it('leads from a rule of an extension to the extension', () => {
    const { rule: _, ...bare } = own
    const html = markup({ rules: [{ ...bare, extension: 'slow-tests' }], edit })
    expect(html).toContain('href="/settings/extensions?at=x-slow-tests"')
    expect(html).not.toContain('id="set-rule-title"')
  })
})

describe('AddRule', () => {
  it('stays in its place for a person who may not add one, and says why', () => {
    expect(render(<AddRule view={viewOf({})} />)).toMatch(/<button[^>]*disabled=""/)
    expect(render(<AddRule view={viewOf({ edit })} />)).not.toContain('disabled')
  })
})
