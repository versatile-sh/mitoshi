import { lazy, Suspense } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { href, type SettingsTab } from '../../app/route'
import { sessionOf } from '../../shell/session'
import { Cell, ErrorState, Page, Skeleton, Tabs, tabIds, type TabItem } from '../../ui'
import { useSettingsQuery } from './api'
import { DataTab } from './DataTab'
import { DetectorsTab } from './DetectorsTab'
import { DisplayTab } from './DisplayTab'
import { GeneralTab } from './GeneralTab'
import type { SettingsDoc } from './model'
import { TokensTab } from './TokensTab'
import './settings.css'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const AiTab = lazy(() => import('./AiTab').then((m) => ({ default: m.AiTab })))

const tabs: TabItem<SettingsTab>[] = [
  { value: 'general', label: 'General' },
  { value: 'detectors', label: 'Detectors' },
  { value: 'display', label: 'Display' },
  { value: 'data', label: 'Data' },
  { value: 'tokens', label: 'Tokens & connection' },
]

const aiTab: TabItem<SettingsTab> = { value: 'ai', label: 'Assistant' }

const panel = (tab: Exclude<SettingsTab, 'ai'>, doc: SettingsDoc) => {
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

/** Settings of this server and this browser, one tab per concern; the page fits the viewport and each tab scrolls inside. */
export const SettingsPage = ({ tab }: { tab: SettingsTab }) => {
  const { data, isLoading, isError, error, refetch } = useSettingsQuery()
  const adminAi = sessionOf(useConfig()).adminAi
  const shown: SettingsTab = tab === 'ai' && !adminAi ? 'general' : tab
  const ids = tabIds('settings', shown)
  return (
    <Page
      title="Settings"
      subtitle="What this server follows, how it detects, and how this browser shows it."
      width="wide"
      className="settings-page"
    >
      <Tabs
        label="Settings sections"
        base="settings"
        value={shown}
        tabs={adminAi ? [...tabs, aiTab] : tabs}
        onChange={(t) => {
          go(href({ name: 'settings', tab: t }))
        }}
      />
      <div className="st-panel" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
        {shown === 'ai' ? (
          <Suspense
            fallback={
              <Cell title="Loading">
                <Skeleton lines={6} />
              </Cell>
            }
          >
            <AiTab />
          </Suspense>
        ) : isLoading ? (
          <Cell title="Loading">
            <Skeleton lines={6} />
          </Cell>
        ) : isError ? (
          <Cell title="Settings">
            <ErrorState error={error} onRetry={() => void refetch()} />
          </Cell>
        ) : data ? (
          panel(shown, data)
        ) : (
          <GuidedEmpty
            title="Settings unavailable"
            why="This server version does not expose its settings."
            action={docsAction('CONFIG.md', 'Read the configuration reference')}
          />
        )}
      </div>
    </Page>
  )
}
