import { useE2EScope } from '../../e2e/e2eApi'
import { Nothing, Panels } from '../../interface/InterfacePage'
import { useFleetInterfaceQuery } from '../../interface/interfaceApi'
import { drawnAs } from '../known'
import { isUnread, NotRead, useOneRepo, Waiting, type PanelProps } from './parts'

/** The panels about the interface that the browser tests see, each alone in its place on a board. */
export const InterfacePanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo() ?? ''
  const query = useFleetInterfaceQuery(useE2EScope(repo))
  const data = query.currentData ?? query.data
  if (isUnread(query)) return <NotRead panel={panel} error={query.error} onRetry={query.refetch} />
  if (!data) return <Waiting panel={panel} />
  if (data.repos.length === 0) return <Nothing id={drawnAs(panel)} kept={data.stored_history} />
  return <Panels data={data} repo={repo} />
}
