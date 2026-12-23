import { useState } from 'react'
import { useFirstLoad } from '../../../ui'
import { trendsCsv, useFleetTrends } from '../../trends/fleetApi'
import { Figures } from '../../trends/FleetTrendsPage'
import { OverTime, type TrendChart } from '../../trends/OverTime'
import { WhatChanged, type TrendList } from '../../trends/WhatChanged'
import { panelOf } from '../known'
import { isUnread, NotRead, useOneRepo, useOneWorkflow, type PanelProps } from './parts'

const charts: Readonly<Record<string, TrendChart>> = {
  'trends-duration': 'duration',
  'trends-results': 'results',
  'trends-success-rate': 'rate',
}

const since: readonly TrendList[] = ['since']
const compared: readonly TrendList[] = ['workflows', 'repositories']

/** The panels of the page about trends, each alone in its place on a board. */
export const TrendsPanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const workflow = useOneWorkflow()
  const [grouped, setGrouped] = useState<TrendList>('workflows')
  const trends = useFleetTrends(repo, workflow)
  const { data, isLoading, isError, error, refetch, arg } = trends
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(trends)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  if (panelOf(panel)?.shape === 'figure') return <Figures data={data} first={first} />
  const shared = { data, first, stale: isError, size: 'fill' } as const
  const chart = charts[panel]
  if (chart) return <OverTime {...shared} named={!(repo && workflow)} chart={chart} />
  const isCompared = panel === 'trends-compared'
  return (
    <WhatChanged
      {...shared}
      asked={isCompared ? grouped : 'since'}
      offered={isCompared ? compared : since}
      scope={{ repo: repo !== undefined, workflow: !isCompared && workflow !== undefined }}
      csv={trendsCsv(arg, 'changes')}
      onList={setGrouped}
    />
  )
}
