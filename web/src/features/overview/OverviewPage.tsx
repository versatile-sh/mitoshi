import { useState } from 'react'
import { timeLabel, useTimeRange } from '../../app/range'
import { Cell, Page, Segmented, Skeleton, useFirstLoad } from '../../ui'
import { ExportsBanner } from '../exports/ExportsBanner'
import { ExtensionPanels } from '../extensions/ExtensionPanels'
import { useFleetRuns } from '../fleet/api'
import { OrgScopePrompt } from './OrgScopePrompt'
import { SetupGuide } from '../onboarding/SetupGuide'
import { usePanelsQuery } from './api'
import { RecentFailures, SlowestWorkflows } from './Attention'
import {
  FleetDistribution,
  FleetTiming,
  FleetFailureRate,
  FleetFailureSources,
  FleetOutcomes,
  HealthByRepo,
} from './FleetPanels'
import { defaultPanels } from './panelConfig'
import { panelRegistry } from './panels'
import { Tiles } from './Tiles'
import '../scope/fit.css'
import './overview.css'

type View = 'fleet' | 'dashboard'

const Dashboard = () => {
  const { data: panels, isLoading } = usePanelsQuery()
  const first = useFirstLoad(isLoading, panels !== undefined)
  if (first)
    return (
      <Cell title="Dashboard" body="list">
        <Skeleton lines={6} />
      </Cell>
    )
  return (
    <div className="panel-grid">
      {(panels ?? defaultPanels).map((spec) => {
        const Panel = panelRegistry[spec.type]
        return (
          <div
            key={spec.id}
            className={`panel panel-${spec.type}`}
            style={{ ['--span' as string]: spec.span }}
          >
            <Panel spec={spec} />
          </div>
        )
      })}
    </div>
  )
}

const FleetExports = () => <ExportsBanner runs={useFleetRuns().runs} />

/** Fleet home: the aggregates of every followed repository, and a way into each one. */
export const OverviewPage = () => {
  const { data: panels } = usePanelsQuery()
  const time = useTimeRange()
  const [view, setView] = useState<View>('fleet')
  const custom = panels !== undefined && panels !== defaultPanels
  return (
    <Page
      title="Home"
      subtitle={`Up to 50 recent runs per repository · ${timeLabel(time).toLowerCase()}`}
      className="fit"
      views={
        custom ? (
          <Segmented
            label="Home view"
            value={view}
            options={[
              { value: 'fleet', label: 'Overview' },
              { value: 'dashboard', label: 'Dashboard' },
            ]}
            onChange={setView}
          />
        ) : undefined
      }
    >
      <div className="page-body fit-body home">
        <div className="home-top">
          <SetupGuide />
          <OrgScopePrompt />
          {view === 'fleet' || !custom ? <FleetExports /> : null}
          {view === 'fleet' || !custom ? <Tiles /> : null}
        </div>
        {view === 'fleet' || !custom ? (
          <div className="home-grid">
            <FleetTiming />
            <FleetFailureRate />
            <HealthByRepo />
            <RecentFailures />
            <SlowestWorkflows />
            <FleetDistribution />
            <FleetOutcomes />
            <FleetFailureSources />
          </div>
        ) : (
          <Dashboard />
        )}
        <ExtensionPanels on="home" />
      </div>
    </Page>
  )
}
