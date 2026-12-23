import { Cell } from '../../../ui'
import { useE2EFleet } from '../../e2e/e2eApi'
import type { ResultsRoute } from '../../e2e/ResultFilters'
import { NoRow } from '../../e2e/ResultLists'
import { Charts, TopErrors, TopFlaky, TopSuites, TopTests } from '../../e2e/ResultsOverview'
import { isSwapping } from '../../e2e/StatList'
import { drawnAs, panelOf } from '../known'
import { isUnread, NotRead, useOneRepo, type PanelProps } from './parts'

const Trend = ({ panel, route }: PanelProps & { route: ResultsRoute }) => {
  const { hourly, query } = useE2EFleet(route.repo ?? '', route)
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
      <Charts route={route} fleet={fleet} hourly={hourly} busy={isSwapping(query)} />
    </div>
  )
}

/** The panels about the results of the browser tests, each alone in its place on a board. */
export const ResultsPanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const route: ResultsRoute = { name: 'e2e', ...(repo ? { repo } : {}) }
  switch (panel) {
    case 'results-flaky':
      return <TopFlaky route={route} />
    case 'results-failing':
      return <TopTests id={panel} route={route} tab="tests" />
    case 'results-slowest':
      return <TopTests id={panel} route={route} tab="slowest" />
    case 'results-suites':
      return <TopSuites route={route} />
    case 'results-errors':
      return <TopErrors route={route} />
    default:
      return <Trend panel={panel} route={route} />
  }
}
