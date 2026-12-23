import { editPlace } from '../../app/address'
import { usePlace } from '../../app/route'
import { Cell, ErrorState } from '../../ui'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { HoursPanel } from './HoursPanel'
import { LabelPanel } from './LabelPanel'
import { DEFAULT_TARGET, targets } from './plan'
import { useWaits } from './useWaits'
import { WaitsPanel, type WaitsBy } from './WaitsPanel'
import './queue.css'

/** What the page keeps in its address: the label that is open, the longest wait the reader accepts, and how the list is grouped. */
const useQueuePlace = () => {
  const [place, change] = usePlaceQuery()
  const asked = Number(place.get('target'))
  const by: WaitsBy = place.get('by') === 'repository' ? 'repository' : 'label'
  return {
    label: place.get('label'),
    target: targets.find((t) => t === asked) ?? DEFAULT_TARGET,
    by,
    onTarget: (target: number): void =>
      change((q) => {
        if (target === DEFAULT_TARGET) q.delete('target')
        else q.set('target', String(target))
      }),
    onBy: (next: WaitsBy): void =>
      change((q) => {
        if (next === 'label') q.delete('by')
        else q.set('by', next)
      }),
  }
}

/** Which jobs wait for a runner, when, and how many runners would be enough: of every followed repository, or of `repo`. */
export const QueuePanels = ({ repo = '' }: { repo?: string }) => {
  const at = usePlace()
  const place = useQueuePlace()
  const { queue, planned, loading, waits } = useWaits(repo)
  const { data: report, isError, error, refetch } = queue
  const open = waits.find((w) => w.group.label === place.label) ?? waits[0]
  const planError = planned.isError ? planned.error : undefined
  const readPlan = (): void => void planned.refetch()
  const grouped = repo === '' && (report?.repos.length ?? 0) > 1
  const waitsPanel = (
    <WaitsPanel
      report={report}
      waits={waits}
      target={place.target}
      picked={open?.group.label}
      hrefOf={(label) => editPlace(at, (q) => q.set('label', label))}
      by={grouped ? place.by : 'label'}
      onBy={grouped ? place.onBy : undefined}
      loading={loading}
      stale={isError && report !== undefined}
    />
  )
  if (isError && !report)
    return (
      <Cell id="queue-waits" size="fill" title="Wait for a runner">
        <ErrorState error={error} repo={repo} onRetry={() => void refetch()} />
      </Cell>
    )
  if (!loading && report && waits.length === 0) return waitsPanel
  return (
    <div className="panel-frame queue-frame">
      {waitsPanel}
      <LabelPanel
        wait={open}
        report={report}
        loading={loading}
        plan={planned.data}
        planError={planError}
        onRetry={readPlan}
        target={place.target}
        onTarget={place.onTarget}
      />
      <HoursPanel
        plan={planned.data}
        error={planError}
        onRetry={readPlan}
        stale={planned.isError && planned.data !== undefined}
      />
    </div>
  )
}
