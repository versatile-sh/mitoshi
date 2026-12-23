import { useMemo } from 'react'
import { useFirstLoad } from '../../ui'
import { useQueue, useQueuePlan } from './api'
import { labelWaits } from './waits'

/** The runner labels with the wait of their jobs and the replay with other numbers of runners, of every followed repository or of `repo`. */
export const useWaits = (repo: string) => {
  const queue = useQueue(repo || undefined)
  const planned = useQueuePlan(repo || undefined)
  const loading = useFirstLoad(queue.isLoading, queue.data !== undefined)
  const waits = useMemo(
    () => labelWaits(queue.data, planned.data?.capacity ?? []),
    [queue.data, planned.data],
  )
  return { queue, planned, loading, waits }
}
