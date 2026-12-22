import { lazy, Suspense, type ReactNode } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { AccessPage, AuditPage, CompliancePage, IntegrationsPage, PolicyPage } from '../../app/pages'
import { href, type SettingsTab } from '../../app/route'
import { sessionOf } from '../../shell/session'
import { Cell, NestedPages, Page, PageBars, SectionTabs, sectionOf, Skeleton, tabIds } from '../../ui'
import { useSettingsQuery } from './api'
import { DetectorsTab } from './DetectorsTab'
import { DisplayTab } from './DisplayTab'
import type { SettingsDoc } from './model'
import { Notice } from './Notice'
import { RepositoriesTab } from './RepositoriesTab'
import { ServerTab } from './ServerTab'
import { TokensTab } from './TokensTab'
import { maySeeTab, settingsSectionsFor, settingsTabInfo, type SettingsReader } from './tabs'
import './settings.css'

const AiTab = lazy(() => import('./AiTab').then((m) => ({ default: m.AiTab })))

const OrgsTab = lazy(() => import('./OrgsTab').then((m) => ({ default: m.OrgsTab })))

const CostTab = lazy(() => import('./CostTab').then((m) => ({ default: m.CostTab })))

const ExtensionsTab = lazy(() =>
  import('../extensions/ExtensionsTab').then((m) => ({ default: m.ExtensionsTab })),
)

type DocTab = 'general' | 'data' | 'detectors' | 'tokens'

const docTabs: Record<DocTab, (props: { doc: SettingsDoc }) => ReactNode> = {
  general: RepositoriesTab,
  data: ServerTab,
  detectors: DetectorsTab,
  tokens: TokensTab,
}

const ownTabs: Partial<Record<SettingsTab, (props: object) => ReactNode>> = {
  display: DisplayTab,
  cost: CostTab,
  orgs: OrgsTab,
  ai: AiTab,
}

const oldTabs: Partial<Record<SettingsTab, (props: object) => ReactNode>> = {
  extensions: ExtensionsTab,
  integrations: IntegrationsPage,
  access: AccessPage,
  policy: PolicyPage,
  audit: AuditPage,
  compliance: CompliancePage,
}

const isDocTab = (tab: SettingsTab): tab is DocTab => tab in docTabs

const FromServer = ({ tab }: { tab: DocTab }) => {
  const { data, isLoading, isError, error, refetch } = useSettingsQuery()
  const Body = docTabs[tab]
  if (data) return <Body doc={data} />
  if (isLoading) return <Notice tab={tab} loading />
  if (isError) return <Notice tab={tab} error={error} onRetry={() => void refetch()} />
  return (
    <Notice
      tab={tab}
      title="Settings are not available"
      why="This version of the server does not say what it is set to. Update it to read and change its settings here."
    />
  )
}

const Closed = ({ tab, who }: { tab: SettingsTab; who: SettingsReader }) => (
  <Notice
    tab={tab}
    title={
      tab === 'ai' ? 'The assistant is not set up on this server' : 'Only an administrator can open this'
    }
    why={
      tab === 'ai'
        ? 'The person who runs the server turns it on in its configuration file, under ai. Then an administrator of the organization finds its settings here.'
        : who.isLocal
          ? 'It belongs to a team server, where people sign in with an account. On your own machine nobody signs in.'
          : 'Ask an administrator of this server for the admin role, or for the change you need.'
    }
  />
)

const Body = ({ tab, who }: { tab: SettingsTab; who: SettingsReader }) => {
  if (!maySeeTab(settingsTabInfo(tab), who)) return <Closed tab={tab} who={who} />
  if (isDocTab(tab)) return <FromServer tab={tab} />
  const Own = ownTabs[tab]
  return Own ? (
    <Suspense fallback={<Notice tab={tab} loading />}>
      <Own />
    </Suspense>
  ) : null
}

/** Settings of this server and this browser, one section per concern: each opens in the same layout and says why when the person may not use it. */
export const SettingsPage = ({ tab }: { tab: SettingsTab }) => {
  const { isAdmin, adminAi, mode } = sessionOf(useConfig())
  const who = { isAdmin, adminAi, isLocal: mode === 'local' }
  const sections = settingsSectionsFor(who, tab)
  const ids = tabIds('settings', sectionOf(sections, tab))
  const Old = maySeeTab(settingsTabInfo(tab), who) ? oldTabs[tab] : undefined
  return (
    <Page
      title="Settings"
      subtitle="What this server follows, how it detects, who may use it, and how this browser shows it."
      width="wide"
    >
      <PageBars>
        <SectionTabs
          label="Settings sections"
          base="settings"
          value={tab}
          sections={sections}
          onChange={(t) => {
            go(href({ name: 'settings', tab: t }))
          }}
        />
      </PageBars>
      {Old ? (
        <div className="st-panel fill-host" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
          <NestedPages value>
            <Suspense
              fallback={
                <Cell title="Loading">
                  <Skeleton lines={6} />
                </Cell>
              }
            >
              <Old />
            </Suspense>
          </NestedPages>
        </div>
      ) : (
        <div className="st-body" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
          <Body tab={tab} who={who} />
        </div>
      )}
    </Page>
  )
}
