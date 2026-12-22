import { useMemo } from 'react'
import { go } from '../../app/navigate'
import type { PerformanceRoute } from '../../app/performance'
import { href } from '../../app/route'
import { Page } from '../../ui'
import { useFleetRuns } from '../fleet/api'
import { RepoFilter } from '../performance/RepoFilter'
import { Queue } from '../trends/Queue'
import { PlanPanels } from './PlanPanels'

/** Fleet queue wait with an optional repository filter. */
export const FleetQueuePage = ({ route }: { route: Extract<PerformanceRoute, { name: 'queue' }> }) => {
  const { only } = route
  const { runs: all } = useFleetRuns()
  const runs = useMemo(() => (only ? all.filter((run) => run.repo === only) : all), [all, only])
  return (
    <Page
      title="Queue time"
      subtitle="How long jobs wait for a runner, when, and how many runners would be enough."
      width="wide"
      actions={
        <RepoFilter
          only={only}
          onSelect={(repo) => go(href({ name: 'queue', ...(repo ? { only: repo } : {}) }))}
        />
      }
    >
      <div className="page-body">
        <Queue repo={only ?? ''} runs={runs}>
          <PlanPanels route={route} />
        </Queue>
      </div>
    </Page>
  )
}
