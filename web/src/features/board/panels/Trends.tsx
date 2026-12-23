import { useVariables } from '../../../app/variables'
import { useFirstLoad } from '../../../ui'
import { Against, Changed, Charts, Figures } from '../../trends/FleetTrendsPage'
import { useFleetTrends } from '../../trends/fleetApi'
import { panelOf } from '../known'
import { isUnread, NotRead, useOneRepo, Waiting, type PanelProps } from './parts'

/** The panels of the page about trends, each alone in its place on a board. */
export const TrendsPanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const { workflow: picked } = useVariables()
  const workflow = repo && picked.length === 1 ? picked[0] : undefined
  const trends = useFleetTrends(repo, workflow)
  const { data, isLoading, error, refetch } = trends
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(trends)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  if (panelOf(panel)?.shape === 'figure') return <Figures data={data} first={first} />
  if (panel === 'trends-changes') return <Changed trends={trends} first={first} />
  if (panel === 'trends-compared') return <Against trends={trends} first={first} />
  return first || !data ? <Waiting panel={panel} /> : <Charts data={data} named={!workflow} />
}
