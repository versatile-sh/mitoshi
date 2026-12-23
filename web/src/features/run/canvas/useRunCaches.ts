import { useState } from 'react'
import { pendingPoll, type RunKey } from '../../../api/api'
import type { RunCaches } from '../../performance/cacheUses'
import { useRunCacheQuery } from '../../performance/runCacheApi'

/** The cache facts of a run, asked again while the server still reads logs; undefined while it says nothing, or when they are not `wanted`. */
export const useRunCaches = ({ repo, id, attempt }: RunKey, wanted = true): RunCaches | undefined => {
  const [pending, setPending] = useState(0)
  const { currentData } = useRunCacheQuery({ repo, id, attempt }, { ...pendingPoll(pending), skip: !wanted })
  const left = currentData?.pending ?? 0
  if (left !== pending) setPending(left)
  return currentData
}
