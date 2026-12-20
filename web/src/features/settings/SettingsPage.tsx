import { lazy, Suspense, type ReactNode } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { AccessPage, AuditPage, CompliancePage, IntegrationsPage, PolicyPage } from '../../app/pages'
import { href, isSettingsSection, type SettingsSection, type SettingsTab } from '../../app/route'
import { sessionOf } from '../../shell/session'
import { Cell, ErrorState, NestedPages, Page, Skeleton, Tabs, tabIds } from '../../ui'
import { useSettingsQuery } from './api'
import { DataTab } from './DataTab'
import { DetectorsTab } from './DetectorsTab'
import { DisplayTab } from './DisplayTab'
import { GeneralTab } from './GeneralTab'
import type { SettingsDoc } from './model'
import { TokensTab } from './TokensTab'
import { visibleSettingsTabs } from './tabs'
import './settings.css'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const sections: Record<SettingsSection, (props: object) => ReactNode> = {
  integrations: IntegrationsPage,
  access: AccessPage,
  audit: AuditPage,
  policy: PolicyPage,
  compliance: CompliancePage,
}

const AiTab = lazy(() => import('./AiTab').then((m) => ({ default: m.AiTab })))

const OrgsTab = lazy(() => import('./OrgsTab').then((m) => ({ default: m.OrgsTab })))

const CostTab = lazy(() => import('./CostTab').then((m) => ({ default: m.CostTab })))

const panel = (tab: Exclude<SettingsTab, 'ai' | 'cost' | 'orgs' | SettingsSection>, doc: SettingsDoc) => {
  switch (tab) {
    case 'general':
      return <GeneralTab doc={doc} />
    case 'detectors':
      return <DetectorsTab doc={doc} />
    case 'display':
      return <DisplayTab />
    case 'data':
      return <DataTab doc={doc} />
    default:
      return <TokensTab doc={doc} />
  }
}

const Settings = ({ tab }: { tab: Exclude<SettingsTab, 'ai' | 'cost' | 'orgs' | SettingsSection> }) => {
  const { data, isLoading, isError, error, refetch } = useSettingsQuery()
  if (isLoading)
    return (
      <Cell title="Loading">
        <Skeleton lines={6} />
      </Cell>
    )
  if (isError)
    return (
      <Cell title="Settings">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  if (!data)
    return (
      <GuidedEmpty
        title="Settings unavailable"
        why="This server version does not expose its settings."
        action={docsAction('CONFIG.md', 'Read the configuration reference')}
      />
    )
  return panel(tab, data)
}

const Section = ({ page }: { page: SettingsSection }) => {
  const Body = sections[page]
  return (
    <NestedPages value>
      <Suspense
        fallback={
          <Cell title="Loading">
            <Skeleton lines={6} />
          </Cell>
        }
      >
        <Body />
      </Suspense>
    </NestedPages>
  )
}

/** Settings of this server and this browser, one tab per concern, with the integrations and the administration pages as tabs of their own; the page flows at its natural height. */
export const SettingsPage = ({ tab }: { tab: SettingsTab }) => {
  const { isAdmin, adminAi } = sessionOf(useConfig())
  const shown: SettingsTab = (tab === 'ai' && !adminAi) || (tab === 'cost' && !isAdmin) || (tab === 'orgs' && !isAdmin) ? 'general' : tab
  const ids = tabIds('settings', shown)
  return (
    <Page
      title="Settings"
      subtitle="What this server follows, how it detects, who may use it, and how this browser shows it."
      width="wide"
    >
      <Tabs
        label="Settings sections"
        base="settings"
        value={shown}
        tabs={visibleSettingsTabs(isAdmin, adminAi, shown).map(({ value, label }) => ({ value, label }))}
        onChange={(t) => {
          go(href({ name: 'settings', tab: t }))
        }}
      />
      <div className="st-panel fill-host" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
        {shown === 'ai' || shown === 'cost' || shown === 'orgs' ? (
          <Suspense
            fallback={
              <Cell title="Loading">
                <Skeleton lines={6} />
              </Cell>
            }
          >
            {shown === 'ai' ? <AiTab /> : shown === 'orgs' ? <OrgsTab /> : <CostTab />}
          </Suspense>
        ) : isSettingsSection(shown) ? (
          <Section page={shown} />
        ) : (
          <Settings tab={shown} />
        )}
      </div>
    </Page>
  )
}
