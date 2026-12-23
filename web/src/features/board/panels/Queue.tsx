import { useState } from 'react'
import { href } from '../../../app/route'
import { useFirstLoad } from '../../../ui'
import { useQueue, useQueuePlan } from '../../queue/api'
import { HoursPanel } from '../../queue/HoursPanel'
import { LabelPanel } from '../../queue/LabelPanel'
import { DEFAULT_TARGET } from '../../queue/plan'
import { useWaits } from '../../queue/useWaits'
import { WaitsPanel } from '../../queue/WaitsPanel'
import { isUnread, NotRead, useOneRepo, type PanelProps } from './parts'

const Hours = ({ repo }: { repo: string | undefined }) => {
  const { data, isError, error, refetch } = useQueuePlan(repo)
  return (
    <HoursPanel
      plan={data}
      error={isError ? error : undefined}
      onRetry={() => void refetch()}
      stale={isError && data !== undefined}
    />
  )
}

const Repositories = ({ panel }: PanelProps) => {
  const queue = useQueue()
  const { data, isLoading, isError, error, refetch } = queue
  const loading = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(queue)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  return (
    <WaitsPanel
      report={data}
      waits={[]}
      target={DEFAULT_TARGET}
      hrefOf={(label) => href({ name: 'queue', label })}
      by="repository"
      loading={loading}
      stale={isError}
    />
  )
}

const Labels = ({ panel, repo }: PanelProps & { repo: string | undefined }) => {
  const [target, setTarget] = useState(DEFAULT_TARGET)
  const { queue, planned, loading, waits } = useWaits(repo ?? '')
  const { data: report, isError, error, refetch } = queue
  if (isUnread(queue)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  return panel === 'queue-load' ? (
    <LabelPanel
      wait={waits[0]}
      report={report}
      loading={loading}
      plan={planned.data}
      planError={planned.isError ? planned.error : undefined}
      onRetry={() => void planned.refetch()}
      target={target}
      onTarget={setTarget}
    />
  ) : (
    <WaitsPanel
      report={report}
      waits={waits}
      target={target}
      hrefOf={(label) => href({ name: 'queue', label, ...(repo ? { only: repo } : {}) })}
      by="label"
      loading={loading}
      stale={isError}
    />
  )
}

/** The panels of the page about waiting, each alone in its place on a board. */
export const QueuePanel = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  switch (panel) {
    case 'queue-hours':
      return <Hours repo={repo} />
    case 'queue-repos':
      return <Repositories panel={panel} />
    default:
      return <Labels panel={panel} repo={repo} />
  }
}
