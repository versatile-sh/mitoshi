import type { PerformanceRoute } from '../../../app/performance'
import { useFirstLoad } from '../../../ui'
import { Suggestions, TimePanel } from '../../tuning/NextView'
import { RunnersView } from '../../tuning/RunnersView'
import { Everyone } from '../../tuning/StorageView'
import { evidenceOf } from '../../tuning/TuningPage'
import { useStorage, useTuning } from '../../tuning/tuningApi'
import { WasteView } from '../../tuning/WasteView'
import { isUnread, NotRead, useOneRepo, type PanelProps } from './parts'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>

const OfReport = ({ panel, route }: PanelProps & { route: TuningRoute }) => {
  const tuning = useTuning(route.only)
  const { data, isLoading, error, refetch } = tuning
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(tuning)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  const lines = evidenceOf(data)
  switch (panel) {
    case 'tuning-next':
      return <Suggestions tuning={tuning} first={first} route={route} size="fill" />
    case 'tuning-waste':
      return <WasteView route={route} tuning={tuning} lines={lines} />
    default:
      return <TimePanel data={data} first={first} route={route} lines={lines} size="fill" />
  }
}

const Caches = () => <Everyone storage={useStorage(undefined)} />

/** The panels of the page about tuning, each alone in its place on a board. */
export const TuningPanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const route: TuningRoute = { name: 'tuning', ...(repo ? { only: repo } : {}) }
  if (panel === 'tuning-usage') return <Caches />
  if (panel === 'tuning-runners') return <RunnersView route={route} />
  return <OfReport panel={panel} route={route} />
}
