import { useState } from 'react'
import { deliveryLists, type DeliveryList, type PerformanceRoute } from '../../../app/performance'
import { useFirstLoad } from '../../../ui'
import { DeliveryCharts } from '../../delivery/DeliveryCharts'
import { DeliveryLists } from '../../delivery/DeliveryLists'
import { Figures, linesOf } from '../../delivery/DeliveryPage'
import { deliveryCsv } from '../../delivery/deliveryApi'
import { useKeptDelivery } from '../../delivery/useKeptDelivery'
import { panelOf } from '../known'
import { isUnread, NotRead, useOneRepo, Waiting, type PanelProps } from './parts'

type DeliveryRoute = Extract<PerformanceRoute, { name: 'delivery' }>

const counted = deliveryLists.filter((l) => l !== 'repositories')

/** The panels of the page about delivery, each alone in its place on a board. */
export const DeliveryPanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const [picked, setPicked] = useState<DeliveryList>('deploys')
  const { delivery, named, keep } = useKeptDelivery(repo)
  const { data, isLoading, error, refetch, arg } = delivery
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(delivery)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  const route: DeliveryRoute = { name: 'delivery', ...(repo ? { only: repo } : {}) }
  const info = panelOf(panel)
  if (info?.shape === 'figure') return <Figures data={first ? undefined : data} route={route} />
  if (first || !data) return <Waiting panel={panel} />
  if (info?.shape === 'chart') return <DeliveryCharts data={data} size="fill" />
  const report = repo ? data.repositories[0] : undefined
  const kept = repo !== undefined && named[repo] !== undefined
  const list = panel === 'delivery-repositories' ? 'repositories' : picked
  return (
    <DeliveryLists
      data={data}
      report={report}
      personal={{ chosen: kept, kept }}
      list={list}
      offered={list === 'repositories' ? [list] : counted}
      size="fill"
      lines={linesOf(data, report)}
      csv={deliveryCsv(arg, list === 'changes' ? 'changes' : undefined)}
      onChoose={keep}
      onList={setPicked}
    />
  )
}
