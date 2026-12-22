import { lazy, Suspense, useMemo } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { timeLabel, useTimeRange } from '../../app/range'
import { href, type HomeTab } from '../../app/route'
import { Cell, Empty, Page, Skeleton, Tabs, tabIds, type TabItem } from '../../ui'
import { ExportsBanner } from '../exports/ExportsBanner'
import { ExtensionPanels } from '../extensions/ExtensionPanels'
import { useExtensionParts } from '../extensions/parts'
import { useFleetRuns } from '../fleet/api'
import { OrgScopePrompt } from './OrgScopePrompt'
import { FirstSetup, SetupGuide, useFirstStart } from '../onboarding/SetupGuide'
import { usePanelsQuery } from './api'
import { FleetPanels } from './FleetPanels'
import '../repos/fleetRepos.css'
import '../run/parts.css'
import '../runs/runs.css'
import { defaultPanels, readPanels } from './panelConfig'
import { Tiles } from './Tiles'
import type { PanelSpec } from './types'
import '../scope/fit.css'
import './overview.css'

export type HomeView = 'overview' | HomeTab

const BASE = 'home'

const tabs: TabItem<HomeView>[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'trends', label: 'Trends' },
  { value: 'health', label: 'Health' },
  { value: 'breakdown', label: 'Breakdown' },
]

const dashboardTab: TabItem<HomeView> = { value: 'dashboard', label: 'Dashboard' }
const extensionsTab: TabItem<HomeView> = { value: 'extensions', label: 'Extensions' }

const Dashboard = lazy(() => import('./Dashboard').then((m) => ({ default: m.Dashboard })))

const FleetExports = () => <ExportsBanner runs={useFleetRuns().runs} />

/** The panels of the configuration the page was opened with until a newer answer comes; not known yet in the sample data, which has them in a file. */
const usePanels = (): PanelSpec[] | undefined => {
  const config = useConfig()
  const { data } = usePanelsQuery()
  const opened = useMemo(() => (config.mode === 'demo' ? undefined : readPanels(config)), [config])
  return data ?? opened
}

const open = (tab: HomeView): void =>
  go(href(tab === 'overview' ? { name: 'overview' } : { name: 'overview', tab }))

/** Fleet home, one screen per question: what needs attention now, how the runs went over time, which repository needs a look, and how the runs split. */
export const OverviewPage = ({ tab }: { tab: HomeView }) => {
  const panels = usePanels()
  const time = useTimeRange()
  const custom = panels !== defaultPanels
  const extended = useExtensionParts().panels.some((p) => p.on.includes('home'))
  const first = useFirstStart()
  const shown = tab === 'dashboard' && !custom ? 'overview' : tab
  const ids = tabIds(BASE, shown)
  return (
    <Page
      title="Home"
      subtitle={`Up to 50 recent runs per repository · ${timeLabel(time).toLowerCase()}`}
      className="fit"
      views={
        <Tabs
          label="Home sections"
          base={BASE}
          value={shown}
          tabs={[
            ...tabs,
            ...(custom ? [dashboardTab] : []),
            ...(extended || shown === 'extensions' ? [extensionsTab] : []),
          ]}
          onChange={open}
        />
      }
    >
      <div
        key={shown}
        className="page-body fit-body home"
        role="tabpanel"
        id={ids.panel}
        aria-labelledby={ids.tab}
      >
        {shown === 'overview' && !first ? (
          <div className="home-top">
            <SetupGuide />
            <OrgScopePrompt />
            <FleetExports />
            <Tiles />
          </div>
        ) : null}
        {shown === 'overview' && first ? (
          <FirstSetup />
        ) : shown === 'dashboard' ? (
          <Suspense
            fallback={
              <Cell title="Dashboard" body="list">
                <Skeleton lines={6} />
              </Cell>
            }
          >
            <Dashboard panels={panels ?? defaultPanels} />
          </Suspense>
        ) : shown === 'extensions' ? (
          extended ? (
            <ExtensionPanels on="home" />
          ) : (
            <Empty title="No extension adds a panel to Home">
              An extension that is switched on in Settings can put its panels here.
            </Empty>
          )
        ) : (
          <FleetPanels view={shown} />
        )}
      </div>
    </Page>
  )
}
