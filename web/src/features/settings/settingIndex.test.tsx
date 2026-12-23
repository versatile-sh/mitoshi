import type { ReactElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import accessBody from '../../../public/demo/admin/access.json'
import complianceBody from '../../../public/demo/admin/compliance.json'
import policyBody from '../../../public/demo/admin/policy/rules.json'
import integrationsBody from '../../../public/demo/integrations.json'
import webhooksBody from '../../../public/demo/integrations/webhooks.json'
import settingsBody from '../../../public/demo/settings.json'
import costBody from '../../../public/demo/settings/cost.json'
import orgsBody from '../../../public/demo/settings/orgs.json'
import { parseRoute, type SettingsTab } from '../../app/route'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import { AccessBody } from '../access/AccessPage'
import { readAccess } from '../access/read'
import { AuditPage } from '../audit/AuditPage'
import { ComplianceBody } from '../compliance/CompliancePage'
import { readCompliance } from '../compliance/read'
import { ExtensionsBody } from '../extensions/ExtensionsTab'
import { extension, extensionsDoc } from '../extensions/testData'
import { IntegrationsBody } from '../integrations/IntegrationsPage'
import { readIntegrations } from '../integrations/read'
import { readWebhooks } from '../integrations/webhooks'
import { readPolicyView } from '../policy/governance'
import { PolicyBody } from '../policy/PolicyPage'
import { AiForm } from './AiTab'
import { readAiDoc } from './aiModel'
import { CostTable } from './CostTab'
import { readCostDoc } from './costModel'
import { DetectorsTab } from './DetectorsTab'
import { DisplayTab } from './DisplayTab'
import { findSettings } from './Finder'
import { readSettings, type SettingsDoc } from './model'
import { OrgsBody } from './OrgsTab'
import { readOrgsDoc } from './orgsModel'
import { RepositoriesTab } from './RepositoriesTab'
import { ServerTab } from './ServerTab'
import { knownSettings, settingEntries, settingHref } from './settingIndex'
import { TokensTab } from './TokensTab'

const must = <T,>(value: T | null | undefined): T => {
  if (value === null || value === undefined) throw new Error('fixture does not parse')
  return value
}

const doc: SettingsDoc = { ...must(readSettings(settingsBody)), writable: true }

const ai = must(
  readAiDoc({
    tenant: 'acme',
    version: 1,
    setting: { enabled: false },
    operator: { enabled: true, providers: [{ id: 'local', locality: 'private', models: ['m'] }] },
  }),
)

const saver = { save: () => {}, saving: false, saved: false, error: undefined, reload: () => {} }

beforeEach(() =>
  vi.stubGlobal('location', { pathname: '/', search: '', hostname: 'localhost', href: 'http://localhost/' }),
)
afterEach(() => vi.unstubAllGlobals())

const sections: [SettingsTab, ReactElement][] = [
  ['general', <RepositoriesTab key="general" doc={doc} />],
  ['display', <DisplayTab key="display" />],
  ['data', <ServerTab key="data" doc={doc} />],
  ['tokens', <TokensTab key="tokens" doc={doc} />],
  ['cost', <CostTable key="cost" doc={must(readCostDoc(costBody))} saver={saver} onSave={() => {}} />],
  ['orgs', <OrgsBody key="orgs" doc={must(readOrgsDoc(orgsBody))} saver={saver} />],
  ['ai', <AiForm key="ai" doc={ai} saver={saver} />],
  [
    'integrations',
    <IntegrationsBody
      key="integrations"
      doc={must(readIntegrations(integrationsBody))}
      hooks={must(readWebhooks(webhooksBody))}
    />,
  ],
  ['extensions', <ExtensionsBody key="extensions" doc={extensionsDoc(extension({}))} locked="" />],
  [
    'access',
    <AccessBody
      key="access"
      access={must(readAccess(accessBody))}
      saver={{ save: () => {}, saving: false, saved: '', problem: '' }}
    />,
  ],
  ['policy', <PolicyBody key="policy" policy={must(readPolicyView(policyBody))} />],
  ['audit', <AuditPage key="audit" />],
  ['compliance', <ComplianceBody key="compliance" c={must(readCompliance(complianceBody))} />],
]

const html = (section: ReactElement): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: 'local', repos: [] }}>{section}</ConfigProvider>
    </Provider>,
  )

const everyone = { isAdmin: true, adminAi: true, isLocal: true }

describe('the settings a person can search for', () => {
  it.each(sections)('are all rows of the section %s', (tab, section) => {
    const out = html(section)
    for (const [id] of must(knownSettings[tab])) expect(out).toContain(`id="set-${id}"`)
  })

  it('name every detector as a row', () => {
    const out = html(<DetectorsTab doc={doc} />)
    for (const d of doc.detectors) expect(out).toContain(`id="set-${d.id}"`)
  })

  it('lead to an address that opens the section and names the row', () => {
    const entry = must(settingEntries(everyone, doc).find((e) => e.id === 'PAR001.ratio'))
    expect(settingHref(entry)).toBe('/settings/detectors?at=PAR001.ratio')
    expect(parseRoute(settingHref(entry))).toMatchObject({ name: 'settings', tab: 'detectors' })
  })

  it('leave out what the person may not open', () => {
    const tabs = new Set(
      settingEntries({ isAdmin: false, adminAi: false, isLocal: true }, doc).map((e) => e.tab),
    )
    expect(tabs).toContain('cost')
    expect(tabs).not.toContain('audit')
    expect(tabs).not.toContain('ai')
  })
})

describe('findSettings', () => {
  const entries = settingEntries(everyone, doc)
  const first = (query: string): string | undefined => findSettings(entries, query)[0]?.id

  it.each([
    ['dark', 'display:theme'],
    ['time zone', 'display:timezone'],
    ['polling', 'data:fast'],
    ['rotate', 'tokens:ingest-token'],
    ['slack', 'integrations:sinks'],
    ['sink', 'integrations:sinks'],
    ['gdpr', 'access:erase'],
    ['shard', 'detectors:PAR001'],
  ])('finds "%s" by what it does, not only by its name', (query, want) => {
    expect(first(query)).toBe(want)
  })

  it('says which other word led to a setting', () => {
    expect(findSettings(entries, 'gdp')[0]).toMatchObject({ detail: 'Access · gdpr' })
  })

  it('shows the sections before anything is typed', () => {
    const ids = findSettings(entries, '').map((e) => e.id)
    expect(ids).toContain('display:')
    expect(ids.every((id) => id.endsWith(':'))).toBe(true)
  })
})
