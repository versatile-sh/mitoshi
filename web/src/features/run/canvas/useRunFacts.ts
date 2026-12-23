import { useEffect, useState } from 'react'
import { pendingPoll } from '../../../api/api'
import type { RunView } from '../../../model/types'
import type { RunCaches } from '../../performance/cacheUses'
import { useRunCacheQuery } from '../../performance/runCacheApi'
import { jobs } from '../derive'
import { NO_GRAPH, type RunGraph } from './graph'
import { useRunGraphQuery } from './graphApi'

/** How long a picture waits for what it still has to learn of its run. */
export const PATIENCE_MS = 600

/** What a picture of a run says besides its jobs: which wait for which, and what the caches did as far as the server knows. */
export type RunFacts = { graph: RunGraph; caches: RunCaches | undefined; ready: boolean }

/** Asks for the facts of a run, the caches again while the server still reads logs. `ready` holds a picture back until they are there, so that it is drawn once and nothing in it moves. */
export const useRunFacts = (view: RunView, withCaches = true): RunFacts => {
  const [pending, setPending] = useState(0)
  const [late, setLate] = useState(false)
  const key = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const graph = useRunGraphQuery({ ...key, jobs: jobs(view).length })
  const caches = useRunCacheQuery(key, { ...pendingPoll(pending), skip: !withCaches })
  const left = caches.currentData?.pending ?? 0
  if (left !== pending) setPending(left)
  const ready = late || !(graph.isLoading || caches.isLoading)
  useEffect(
    function drawWithoutThem() {
      if (ready) return undefined
      const timer = setTimeout(() => setLate(true), PATIENCE_MS)
      return () => clearTimeout(timer)
    },
    [ready],
  )
  return { graph: graph.data ?? NO_GRAPH, caches: caches.currentData, ready }
}
