import { useState } from 'react'
import type { InterfaceRoute } from '../../../app/route'
import type { Measure } from '../../interface/fleet'
import { boardLists, TrendPanel, type FleetProps } from '../../interface/FleetPanels'
import { Nothing } from '../../interface/InterfacePage'
import { useFleetInterfaceQuery } from '../../interface/interfaceApi'
import { useWindowArg } from '../../performance/useWindow'
import { drawnAs, panelOf } from '../known'
import { isUnread, NotRead, useOneRepo, Waiting, type PanelProps } from './parts'

const Trend = (props: FleetProps) => {
  const [picked, setPicked] = useState<Measure>('use')
  return <TrendPanel {...props} size="m" picked={picked} onPick={setPicked} />
}

/** The panels about the interface that the tests see, each alone in its place on a board. */
export const InterfacePanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const route: InterfaceRoute = { name: 'interface', ...(repo ? { only: repo } : {}) }
  const query = useFleetInterfaceQuery(useWindowArg(repo))
  const data = query.currentData ?? query.data
  if (isUnread(query)) return <NotRead panel={panel} error={query.error} onRetry={query.refetch} />
  if (!data) return <Waiting panel={panel} />
  if (data.repos.length === 0) return <Nothing id={drawnAs(panel)} kept={data.stored_history} />
  const List = boardLists[panel]
  return List ? (
    <List id={panel} title={panelOf(panel)?.title ?? panel} data={data} route={route} />
  ) : (
    <Trend data={data} route={route} />
  )
}
