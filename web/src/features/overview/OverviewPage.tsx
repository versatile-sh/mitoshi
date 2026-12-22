import { lazy, Suspense, useMemo, useState } from 'react'
import { useConfig } from '../../app/config'
import { timeLabel, useTimeRange } from '../../app/range'
import { Cell, Page, Segmented, Skeleton } from '../../ui'
import { ExportsBanner } from '../exports/ExportsBanner'
import { ExtensionPanels } from '../extensions/ExtensionPanels'
import { useFleetRuns } from '../fleet/api'
import { OrgScopePrompt } from './OrgScopePrompt'
import { SetupGuide } from '../onboarding/SetupGuide'
import { usePanelsQuery } from './api'
import { FleetPanels } from './FleetPanels'
import '../run/parts.css'
import '../runs/runs.css'
import { defaultPanels, readPanels } from './panelConfig'
import { Tiles } from './Tiles'
import type { PanelSpec } from './types'
import '../scope/fit.css'
import './overview.css'

type View = 'fleet' | 'dashboard'

const loadDashboard = () => import('./Dashboard')

const Dashboard = lazy(() => loadDashboard().then((m) => ({ default: m.Dashboard })))

const warmDashboard = (): void => void loadDashboard().catch(() => undefined)

const FleetExports = () => <ExportsBanner runs={useFleetRuns().runs} />

/** The panels of the configuration the page was opened with until a newer answer comes; not known yet in the sample data, which has them in a file. */
const usePanels = (): PanelSpec[] | undefined => {
  const config = useConfig()
  const { data } = usePanelsQuery()
  const opened = useMemo(() => (config.mode === 'demo' ? undefined : readPanels(config)), [config])
  return data ?? opened
}

/** Fleet home: what needs attention first, how the runs of every followed repository went, and a way into each one. */
export const OverviewPage = () => {
  const panels = usePanels()
  const time = useTimeRange()
  const [view, setView] = useState<View>('fleet')
  const custom = panels !== defaultPanels
  const fleet = view === 'fleet' || !custom
  return (
    <Page
      title="Home"
      subtitle={`Up to 50 recent runs per repository · ${timeLabel(time).toLowerCase()}`}
      className="fit"
      views={
        custom ? (
          <span onPointerEnter={warmDashboard} onFocus={warmDashboard}>
            <Segmented
              label="Home view"
              value={view}
              options={[
                { value: 'fleet', label: 'Overview' },
                { value: 'dashboard', label: 'Dashboard' },
              ]}
              onChange={setView}
            />
          </span>
        ) : undefined
      }
    >
      <div className="page-body fit-body home">
        <div className="home-top">
          <SetupGuide />
          <OrgScopePrompt />
          {fleet ? <FleetExports /> : null}
          {fleet ? <Tiles /> : null}
        </div>
        {fleet ? (
          <FleetPanels />
        ) : (
          <Suspense
            fallback={
              <Cell title="Dashboard" body="list">
                <Skeleton lines={6} />
              </Cell>
            }
          >
            <Dashboard panels={panels ?? defaultPanels} />
          </Suspense>
        )}
        <ExtensionPanels on="home" />
      </div>
    </Page>
  )
}
