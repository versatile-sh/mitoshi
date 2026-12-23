import { Cell } from '../../../ui'
import { useE2EFleet } from '../../e2e/e2eApi'
import type { ResultsRoute } from '../../e2e/openIn'
import { NoRow } from '../../e2e/ResultLists'
import { chartOf, ChartPanel, ErrorsPanel, SuitesPanel, TestsPanel, testsOf } from '../../e2e/ResultPanels'
import { isSwapping } from '../../e2e/StatList'
import { drawnAs, panelOf } from '../known'
import { isUnread, NotRead, useOneRepo, type PanelProps } from './parts'

const Trend = ({ panel, route }: PanelProps & { route: ResultsRoute }) => {
  const { hourly, query } = useE2EFleet(route.only ?? '', route)
  const fleet = query.data?.pages[0]
  if (isUnread(query)) return <NotRead panel={panel} error={query.error} onRetry={query.refetch} />
  if (fleet && fleet.run_count === 0)
    return (
      <Cell id={drawnAs(panel)} title={panelOf(panel)?.title ?? panel} data={[]}>
        <NoRow route={route} kept={fleet.coverage.stored_history} />
      </Cell>
    )
  return (
    <div className="e2e-colors">
      <ChartPanel
        id={drawnAs(panel)}
        view={chartOf[panel] ?? 'runs'}
        route={route}
        fleet={fleet}
        hourly={hourly}
        busy={isSwapping(query)}
      />
    </div>
  )
}

/** The panels about the test results of the time range, each alone in its place on a board. */
export const ResultsPanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const route: ResultsRoute = { name: 'e2e', ...(repo ? { only: repo } : {}) }
  const tab = testsOf[panel]
  if (tab) return <TestsPanel id={panel} route={route} tab={tab} />
  if (panel === 'results-suites') return <SuitesPanel route={route} />
  if (panel === 'results-errors') return <ErrorsPanel route={route} />
  return <Trend panel={panel} route={route} />
}
