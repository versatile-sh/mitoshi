import { Suspense, useMemo } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { BoardActions, BoardList, Dashboard, EditTools } from '../../app/pages'
import { timeLabel, useTimeRange } from '../../app/range'
import { href, type HomeTab } from '../../app/route'
import { Button, Cell, Empty, Page, Skeleton, Tabs, tabIds, type TabItem } from '../../ui'
import { useIsEditing } from '../board/editing'
import { boardPlace, STANDARD, useOpenBoard } from '../board/open'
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
import { readPanels } from './panelConfig'
import { Tiles } from './Tiles'
import type { PanelSpec } from './types'
import './overview.css'

export type HomeView = 'overview' | HomeTab

const BASE = 'home'

const tabs: TabItem<HomeView>[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'trends', label: 'Trends' },
  { value: 'health', label: 'Health' },
  { value: 'breakdown', label: 'Breakdown' },
]

const extensionsTab: TabItem<HomeView> = { value: 'extensions', label: 'Extensions' }

const waiting = (
  <Cell title="Dashboard" body="list" size="fill">
    <Skeleton lines={6} />
  </Cell>
)

const edit = (
  <span className="toolbar">
    <Button icon="pencil" disabled>
      Edit
    </Button>
  </span>
)

const FleetExports = () => <ExportsBanner runs={useFleetRuns().runs} />

/** The panels of the configuration the page was opened with until a newer answer comes; not known yet in the sample data, which has them in a file. */
const usePanels = (): readonly PanelSpec[] | undefined => {
  const config = useConfig()
  const { data } = usePanelsQuery()
  const opened = useMemo(() => (config.mode === 'demo' ? undefined : readPanels(config)), [config])
  return data ?? opened
}

const useDashboardTab = (panels: readonly PanelSpec[] | undefined): TabItem<HomeView> => {
  const { name } = useOpenBoard()
  const list = panels && {
    label: 'Dashboards',
    children: (close: () => void) => (
      <Suspense fallback={<Skeleton lines={4} />}>
        <BoardList panels={panels} close={close} />
      </Suspense>
    ),
  }
  return { value: 'dashboard', label: name, ...(list ? { list } : {}) }
}

const useOpenTab = (): ((tab: HomeView) => void) => {
  const { id } = useOpenBoard()
  return (tab) =>
    go(
      tab === 'dashboard' && id !== STANDARD
        ? boardPlace(id)
        : href({ name: 'overview', ...(tab === 'overview' ? {} : { tab }) }),
    )
}

/** Fleet home, one screen per question: what needs attention now, how the runs went over time, which repository needs a look, and how the runs split. */
export const OverviewPage = ({ tab }: { tab: HomeView }) => {
  const panels = usePanels()
  const time = useTimeRange()
  const extended = useExtensionParts().panels.some((p) => p.on.includes('home'))
  const first = useFirstStart()
  const isEditing = useIsEditing() && tab === 'dashboard'
  const dashboard = useDashboardTab(panels)
  const open = useOpenTab()
  const ids = tabIds(BASE, tab)
  return (
    <Page
      title="Home"
      subtitle={`Up to 50 recent runs per repository · ${timeLabel(time).toLowerCase()}`}
      views={
        <Tabs
          label="Home sections"
          base={BASE}
          value={tab}
          tabs={[...tabs, dashboard, ...(extended || tab === 'extensions' ? [extensionsTab] : [])]}
          onChange={open}
        />
      }
      tools={
        isEditing && panels ? (
          <Suspense fallback={<span className="toolbar" />}>
            <EditTools panels={panels} />
          </Suspense>
        ) : undefined
      }
      actions={
        tab === 'dashboard' ? (
          <Suspense fallback={edit}>{panels ? <BoardActions panels={panels} /> : edit}</Suspense>
        ) : undefined
      }
    >
      <div key={tab} className="page-body fill-host" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
        {tab === 'overview' && !first ? (
          <>
            <SetupGuide />
            <OrgScopePrompt />
            <FleetExports />
            <Tiles />
          </>
        ) : null}
        {tab === 'overview' && first ? (
          <FirstSetup />
        ) : tab === 'dashboard' ? (
          <Suspense fallback={waiting}>{panels ? <Dashboard panels={panels} /> : waiting}</Suspense>
        ) : tab === 'extensions' ? (
          extended ? (
            <ExtensionPanels on="home" />
          ) : (
            <Empty title="No extension adds a panel to Home">
              An extension that is switched on in Settings can put its panels here.
            </Empty>
          )
        ) : (
          <FleetPanels view={tab} />
        )}
      </div>
    </Page>
  )
}
