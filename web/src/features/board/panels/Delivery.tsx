import { useState } from 'react'
import type { DeliveryList, PerformanceRoute } from '../../../app/performance'
import { useFirstLoad } from '../../../ui'
import { Charts, Figures, linesOf, Lists, Repositories } from '../../delivery/DeliveryPage'
import { deliveryCsv } from '../../delivery/deliveryApi'
import { useKeptDelivery } from '../../delivery/useKeptDelivery'
import { panelOf } from '../known'
import { isUnread, NotRead, useOneRepo, Waiting, type PanelProps } from './parts'

type DeliveryRoute = Extract<PerformanceRoute, { name: 'delivery' }>

/** The panels of the page about delivery, each alone in its place on a board. */
export const DeliveryPanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const [list, setList] = useState<DeliveryList>('deploys')
  const { delivery, keep } = useKeptDelivery(repo)
  const { data, isLoading, error, refetch, arg } = delivery
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(delivery)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  const route: DeliveryRoute = { name: 'delivery', list, ...(repo ? { only: repo } : {}) }
  if (panelOf(panel)?.shape === 'figure') return <Figures data={data} first={first} route={route} />
  if (first || !data) return <Waiting panel={panel} />
  if (panel === 'delivery-repositories')
    return <Repositories data={data} route={route} lines={linesOf(data, undefined)} onChoose={keep} />
  if (panel === 'delivery-list')
    return (
      <Lists
        data={data}
        route={route}
        csv={(l) => deliveryCsv(arg, l === 'changes' ? 'changes' : undefined)}
        onList={setList}
      />
    )
  return <Charts data={data} />
}
