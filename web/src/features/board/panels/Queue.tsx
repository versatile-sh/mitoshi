import { useState } from 'react'
import { href } from '../../../app/route'
import { useFirstLoad } from '../../../ui'
import { DEFAULT_TARGET } from '../../queue/plan'
import { Hours, Load, Others, Targets } from '../../queue/PlanPanels'
import { useQueuePlan } from '../../queue/planApi'
import { useQueue } from '../../trends/api'
import { Queue } from '../../trends/Queue'
import { isUnread, NotRead, useOneRepo, type PanelProps } from './parts'

const OfPlan = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const plan = useQueuePlan(repo)
  const [picked, setPicked] = useState<string>()
  const [target, setTarget] = useState(DEFAULT_TARGET)
  const { data, isLoading, error, refetch } = plan
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(plan)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  const capacity = data?.capacity ?? []
  const open = capacity.find((c) => c.label === picked) ?? capacity[0]
  switch (panel) {
    case 'queue-hours':
      return <Hours plan={plan} />
    case 'queue-load':
      return <Load repo={repo ?? ''} label={picked ?? open?.label} capacity={capacity} onLabel={setPicked} />
    case 'queue-needs':
      return (
        <Targets
          capacity={capacity}
          first={first}
          target={target}
          open={undefined}
          hrefOf={(label) => href({ name: 'queue', label, ...(repo ? { only: repo } : {}) })}
          onTarget={setTarget}
        />
      )
    default:
      return <Others open={open} first={first} target={target} />
  }
}

const OfJobs = ({ panel }: PanelProps) => {
  const one = useOneRepo()
  const repo = panel === 'queue-repos' ? '' : (one ?? '')
  const queue = useQueue(repo)
  if (isUnread(queue)) return <NotRead panel={panel} error={queue.error} onRetry={queue.refetch} />
  return <Queue repo={repo} />
}

const planned: ReadonlySet<string> = new Set(['queue-hours', 'queue-load', 'queue-needs', 'queue-curve'])

/** The panels of the page about waiting, each alone in its place on a board. */
export const QueuePanel = ({ panel }: PanelProps) =>
  planned.has(panel) ? <OfPlan panel={panel} /> : <OfJobs panel={panel} />
