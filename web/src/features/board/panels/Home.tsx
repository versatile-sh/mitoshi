import { createElement, useMemo, type ComponentType } from 'react'
import { matchesRepo, useVariables } from '../../../app/variables'
import { own } from '../../../lib/own'
import { Cell, Stat, useFirstLoad } from '../../../ui'
import { NoFollowedRepos } from '../../onboarding/empty'
import { useOverview } from '../../overview/api'
import { DurationDistribution } from '../../overview/DurationDistribution'
import { FleetFailureRate, FleetRuns, FleetTiming, FleetWait } from '../../overview/FleetPanels'
import { HealthByRepo } from '../../overview/HealthByRepo'
import { NeedsAttention } from '../../overview/NeedsAttention'
import { NowStat, ReposPanel } from '../../overview/panels'
import { RunsByWorkflow } from '../../overview/RunsByWorkflow'
import { SlowestWorkflows } from '../../overview/SlowestWorkflows'
import { useTiles } from '../../overview/Tiles'
import { useFleetView, type FleetView } from '../../overview/useFleetView'
import { WhenRunsStart } from '../../overview/WhenRunsStart'
import { SlowAndFragile } from '../../repos/RepoCharts'
import { TrendTiles } from '../../trends/TrendTiles'
import { drawnAs, panelOf } from '../catalog'
import { OpenPrs } from './OpenPrs'
import { RecentRuns } from './RecentRuns'

type PanelProps = { panel: string }

const FigureOfRange = ({ panel }: PanelProps) => {
  const { tiles, failed } = useTiles()
  const info = panelOf(panel)
  if (failed && info)
    return <Stat id={drawnAs(panel)} title={info.title} info={info.asks} off="The runs could not be read." />
  return <TrendTiles {...tiles} />
}

const SlowRepos = () => {
  const { data, isLoading } = useOverview()
  const loading = useFirstLoad(isLoading, data !== undefined)
  const vars = useVariables()
  const cards = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  if (!loading && cards.length === 0)
    return (
      <Cell id="home-fragile" body="chart" title="Slow and fragile">
        <NoFollowedRepos />
      </Cell>
    )
  return <SlowAndFragile cards={cards} window={data?.window} loading={loading} />
}

const Spread = ({ fleet: { runs, first, stale } }: { fleet: FleetView }) => (
  <DurationDistribution id="home-duration-bands" size="fill" runs={runs} loading={first} stale={stale} />
)

const BusyHours = ({ fleet }: { fleet: FleetView }) => <WhenRunsStart fleet={fleet} kept />

const ofFleet = (Draw: ComponentType<{ fleet: FleetView }>): ComponentType<PanelProps> =>
  function OfFleet() {
    return createElement(Draw, { fleet: useFleetView() })
  }

const drawn: Readonly<Record<string, ComponentType<PanelProps>>> = {
  'run-count': FigureOfRange,
  'failure-rate': FigureOfRange,
  duration: FigureOfRange,
  wait: FigureOfRange,
  cost: FigureOfRange,
  'branch-health': FigureOfRange,
  'time-to-green': FigureOfRange,
  'in-flight': FigureOfRange,
  'failed-today': () => <NowStat metric="failed_24h" />,
  'success-week': () => <NowStat metric="success_rate_7d" />,
  'pr-count': () => <NowStat metric="open_prs" />,
  'runs-trend': ofFleet(FleetRuns),
  'failure-trend': ofFleet(FleetFailureRate),
  'duration-trend': ofFleet(FleetTiming),
  'wait-trend': ofFleet(FleetWait),
  'duration-spread': ofFleet(Spread),
  'busy-hours': ofFleet(BusyHours),
  'slow-repos': SlowRepos,
  slowest: ofFleet(SlowestWorkflows),
  attention: ofFleet(NeedsAttention),
  'by-workflow': ofFleet(RunsByWorkflow),
  'repo-health': HealthByRepo,
  repos: ReposPanel,
  'recent-runs': ofFleet(RecentRuns),
  'open-prs': OpenPrs,
}

/** The panels of Home, each alone in its place on a board. */
export const HomePanel = ({ panel }: PanelProps) => {
  const draw = own(drawn, panel)
  return draw ? createElement(draw, { panel }) : null
}
