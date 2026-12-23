import { Suspense, type ReactNode } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { settingsParts } from '../../app/pages'
import { href, type SettingsTab } from '../../app/route'
import { useMedia } from '../../lib/media'
import { sessionOf } from '../../shell/session'
import { Page, PageBars, SectionTabs, sectionOf, tabIds } from '../../ui'
import { STACKED } from '../run/Detail'
import { useSettingsQuery } from './api'
import { DetectorsTab } from './DetectorsTab'
import { DisplayTab } from './DisplayTab'
import { Finder } from './Finder'
import type { SettingsDoc } from './model'
import { Notice } from './Notice'
import { RepositoriesTab } from './RepositoriesTab'
import { ServerTab } from './ServerTab'
import { TokensTab } from './TokensTab'
import { maySeeTab, settingsSectionsFor, settingsTabInfo, type SettingsReader } from './tabs'
import './settings.css'

type DocTab = 'general' | 'data' | 'detectors' | 'tokens'

const docTabs: Record<DocTab, (props: { doc: SettingsDoc }) => ReactNode> = {
  general: RepositoriesTab,
  data: ServerTab,
  detectors: DetectorsTab,
  tokens: TokensTab,
}

const ownTabs: Record<Exclude<SettingsTab, DocTab>, (props: object) => ReactNode> = {
  display: DisplayTab,
  cost: settingsParts.cost,
  orgs: settingsParts.orgs,
  ai: settingsParts.ai,
  integrations: settingsParts.integrations,
  extensions: settingsParts.extensions,
  access: settingsParts.access,
  policy: settingsParts.policy,
  audit: settingsParts.audit,
  compliance: settingsParts.compliance,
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

const Closed = ({ tab, who }: { tab: SettingsTab; who: SettingsReader }) => {
  if (tab === 'ai')
    return (
      <Notice
        tab={tab}
        title="The assistant is not set up on this server"
        why="The person who runs the server turns it on in its configuration file, under ai. Then an administrator of the organization finds its settings here."
        guide={{ label: 'How to turn it on', slug: '18-ai-assistant', at: 'turn-it-on' }}
      />
    )
  if (who.isLocal)
    return (
      <Notice
        tab={tab}
        title="Only a team server has this"
        why="There people sign in with an account. On your own machine nobody signs in, so there is nothing to set here."
        guide={{ label: 'What a team server is', slug: '06-team-server' }}
      />
    )
  return (
    <Notice
      tab={tab}
      title="Only an administrator can open this"
      why="Ask an administrator of this server for the admin role, or for the change you need."
    />
  )
}

const Body = ({ tab, who }: { tab: SettingsTab; who: SettingsReader }) => {
  if (!maySeeTab(settingsTabInfo(tab), who)) return <Closed tab={tab} who={who} />
  if (isDocTab(tab)) return <FromServer tab={tab} />
  const Own = ownTabs[tab]
  return (
    <Suspense fallback={<Notice tab={tab} loading />}>
      <Own />
    </Suspense>
  )
}

/** Settings of this server and this browser, one section per concern: each opens in the same layout and says why when the person may not use it. */
export const SettingsPage = ({ tab }: { tab: SettingsTab }) => {
  const { isAdmin, adminAi, mode } = sessionOf(useConfig())
  const who = { isAdmin, adminAi, isLocal: mode === 'local' }
  const sections = settingsSectionsFor(who, tab)
  const stacked = useMedia(STACKED)
  const ids = tabIds('settings', sectionOf(sections, tab))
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
          {...(stacked ? { tools: <Finder /> } : {})}
          onChange={(t) => {
            go(href({ name: 'settings', tab: t }))
          }}
        />
      </PageBars>
      <div className="st-body" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
        <Body tab={tab} who={who} />
      </div>
    </Page>
  )
}
