import { useEffect, useMemo, useState } from 'react'
import { pendingPoll } from '../../../api/api'
import type { JobView, RunView } from '../../../model/types'
import type { RunCaches } from '../../performance/cacheUses'
import { useRunCacheQuery } from '../../performance/runCacheApi'
import { isKept } from '../derive'
import { jobsIn, NO_GRAPH, type RunGraph } from './graph'
import { graphArg, useRunGraphQuery } from './graphApi'

/** How long a picture waits for what it still has to learn of its run: longer for which job waits for which, since without it everything stands somewhere else. */
export const PATIENCE_MS = { graph: 1500, caches: 600 }

const useMoment = (asking: boolean, patience: number): boolean => {
  const [late, setLate] = useState(false)
  useEffect(
    function drawWithoutIt() {
      if (!asking) return undefined
      const timer = setTimeout(() => setLate(true), patience)
      return () => {
        clearTimeout(timer)
        setLate(false)
      }
    },
    [asking, patience],
  )
  return asking && !late
}

/** What a picture of a run is drawn from: its jobs, which of them wait for which, and what the caches did as far as the server knows. */
export type RunFacts = {
  jobs: readonly JobView[]
  graph: RunGraph
  caches: RunCaches | undefined
  ready: boolean
}

/** What the caches did for the jobs that an attempt ran itself; the server tells it of every job that GitHub lists. */
const ranCaches = (caches: RunCaches | undefined, jobs: readonly JobView[]): RunCaches | undefined => {
  const kept = new Set(jobs.filter(isKept).map((j) => j.id))
  return caches && kept.size > 0 ? { ...caches, jobs: caches.jobs.filter((j) => !kept.has(j.jobId)) } : caches
}

/** Asks for the facts of a run, the caches again while the server still reads logs. `ready` holds a picture back until they are there, and a job that appears later is held back until it is known what it waits for, so that each is drawn once and nothing moves. */
export const useRunFacts = (view: RunView, withCaches = true): RunFacts => {
  const [pending, setPending] = useState(0)
  const key = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const graph = useRunGraphQuery(graphArg(view))
  const caches = useRunCacheQuery(key, { ...pendingPoll(pending), skip: !withCaches })
  const left = caches.currentData?.pending ?? 0
  if (left !== pending) setPending(left)
  const waitsForGraph = useMoment(graph.isLoading, PATIENCE_MS.graph)
  const waitsForCaches = useMoment(caches.isLoading, PATIENCE_MS.caches)
  const known = graph.data ?? NO_GRAPH
  const holds = useMoment(
    !graph.isLoading && !graph.isError && graph.currentData === undefined,
    PATIENCE_MS.graph,
  )
  const jobs = useMemo(
    () => (holds ? jobsIn(known, view.jobs ?? []) : (view.jobs ?? [])),
    [holds, known, view.jobs],
  )
  const ran = useMemo(() => ranCaches(caches.currentData, view.jobs ?? []), [caches.currentData, view.jobs])
  return { jobs, graph: known, caches: ran, ready: !waitsForGraph && !waitsForCaches }
}
