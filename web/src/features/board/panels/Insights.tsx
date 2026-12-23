import { useMemo, useState } from 'react'
import { setVariable, useVariables } from '../../../app/variables'
import { nameOf } from '../../../lib/repo'
import { useFirstLoad } from '../../../ui'
import { useRepoList } from '../../fleet/api'
import { useInsights } from '../../insights/api'
import { rankInsights } from '../../insights/derive'
import {
  filterInsights,
  rankSavings,
  readInsightFilter,
  writeInsightFilter,
  type InsightFilter,
} from '../../insights/fleet'
import { Figures, SavingsBars } from '../../insights/FleetInsightsPage'
import { Ranking } from '../../insights/Ranking'
import { detectorNames, noCoverage } from '../../insights/types'
import { isUnread, NotRead, type PanelProps } from './parts'

const plain = readInsightFilter(new URLSearchParams())

const toDetector = (id: string): string => {
  const query = new URLSearchParams()
  writeInsightFilter(query, { detectors: [id] })
  return `/insights?${query.toString()}`
}

const pickRepo = (id: string): void => setVariable('repo', [id])

type Insights = ReturnType<typeof useInsights>
type Drawn = PanelProps & { read: Insights; loading: boolean }

const Impact = ({ read: { data }, loading }: Drawn) => {
  const [filter, setFilter] = useState(plain)
  const insights = useMemo(() => rankInsights(data?.groups ?? []), [data])
  const shown = useMemo(() => filterInsights(insights, filter), [insights, filter])
  return (
    <Ranking
      insights={insights}
      shown={shown}
      filter={filter}
      coverage={data?.coverage ?? noCoverage}
      loading={loading}
      room
      more={undefined}
      onFilter={(next: Partial<InsightFilter>) => setFilter((f) => ({ ...f, ...next }))}
    />
  )
}

const Savings = ({ panel, read: { data, everywhere }, loading }: Drawn) => {
  const { repo } = useVariables()
  const byRepo = panel === 'insights-by-repository'
  const rows = useMemo(
    () =>
      byRepo ? rankSavings(everywhere, (g) => g.repo) : rankSavings(data?.groups ?? [], (g) => g.detector),
    [byRepo, data, everywhere],
  )
  return byRepo ? (
    <SavingsBars
      id="insights-by-repository"
      title="Savings by repository"
      info="What the largest finding of each workflow would win back a week, by repository. Choose one to see only its runs on the dashboard."
      rows={rows}
      noun="repository"
      picked={repo}
      loading={loading}
      size="fill"
      labelOf={nameOf}
      onPick={pickRepo}
    />
  ) : (
    <SavingsBars
      id="insights-by-detector"
      title="Savings by detector"
      info="What the largest finding of each detector in each workflow would win back a week. Detectors can point at the same minutes, so read each bar alone. Open one to see its insights."
      rows={rows}
      noun="detector"
      picked={[]}
      loading={loading}
      size="fill"
      labelOf={(id) => detectorNames[id] ?? id}
      toOf={toDetector}
    />
  )
}

const Headline = ({ read: { data }, loading }: Drawn) => {
  const followed = useRepoList()
  const { repo } = useVariables()
  const groups = useMemo(() => data?.groups ?? [], [data])
  const insights = useMemo(() => rankInsights(groups), [groups])
  const bars = useMemo(() => rankSavings(groups, (g) => g.repo), [groups])
  return (
    <Figures
      insights={insights}
      bars={bars}
      groups={groups}
      followed={repo.length || followed.length}
      loading={loading}
    />
  )
}

/** The panels of the page about insights, each alone in its place on a board. */
export const InsightsPanel = ({ panel }: PanelProps) => {
  const read = useInsights()
  const loading = useFirstLoad(read.isLoading, read.data !== undefined)
  if (isUnread(read)) return <NotRead panel={panel} error={read.error} onRetry={read.refetch} />
  switch (panel) {
    case 'insights':
      return <Impact panel={panel} read={read} loading={loading} />
    case 'insights-by-detector':
    case 'insights-by-repository':
      return <Savings panel={panel} read={read} loading={loading} />
    default:
      return <Headline panel={panel} read={read} loading={loading} />
  }
}
