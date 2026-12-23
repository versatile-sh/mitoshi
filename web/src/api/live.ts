import { original } from '@reduxjs/toolkit'
import { copyWithStructuralSharing } from '@reduxjs/toolkit/query'
import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { useAppDispatch } from '../app/hooks'
import { setLive } from '../app/uiSlice'
import { lookForVersion } from '../app/version'
import { isRunSummaries, isRunView } from '../model/guards'
import { applyEvent } from '../features/livetests/derive'
import { readBatch, type TestBatch } from '../features/livetests/types'
import { gather, type Gather } from '../lib/gather'
import { underWorkflow } from '../lib/workflow'
import type { LiveEvent, RunView } from '../model/types'
import { hearNews, readAgain } from './answers'
import { api, currentTransport, type RunKey } from './api'
import { openStream, type LiveState } from './stream'

const useStream = (url: string | null, accept: (e: LiveEvent) => void): LiveState => {
  const dispatch = useAppDispatch()
  const [state, setState] = useState<LiveState>(url === null ? 'static' : 'connecting')
  const onEvent = useEffectEvent(accept)
  useEffect(
    function syncEventStream() {
      const news = hearNews(dispatch)
      const stop = openStream(url, {
        onEvent: (e) => {
          if (!news.take(e)) onEvent(e)
        },
        onState: (s) => {
          setState(s)
          dispatch(setLive({ state: s, at: Date.now() }))
        },
        onReconnect: () => {
          dispatch(readAgain())
          void lookForVersion()
        },
      })
      return () => {
        stop()
        news.stop()
        dispatch(setLive({ state: 'connecting', at: null }))
      }
    },
    [dispatch, url],
  )
  return state
}

export const useLiveRuns = (repo: string): LiveState => {
  const dispatch = useAppDispatch()
  return useStream(currentTransport().stream({ repo }), (e) => {
    if (e.type !== 'runs' || !isRunSummaries(e.data)) return
    void dispatch(api.util.upsertQueryData('runs', { repo }, e.data.map(underWorkflow)))
  })
}

/** Whether a streamed view belongs to the attempt the page shows; attempt 0 follows the latest. */
export const viewOfAttempt = (view: { run: { attempt: number } }, attempt: number): boolean =>
  attempt === 0 || view.run.attempt === attempt

type SentTests = { batch: TestBatch; of: number; now: number }

const TESTS_MS = 1000

/** Puts the live test batches of a run into its cache, at most once a second however many machines send them. */
const useLiveTests = ({ repo, id, attempt }: RunKey): ((sent: SentTests) => void) => {
  const dispatch = useAppDispatch()
  const held = useRef<Gather<SentTests> | null>(null)
  useEffect(
    function takeBatches() {
      const run = { repo, id, attempt }
      const batches = gather<SentTests>(TESTS_MS, (all) => {
        let stale = false
        dispatch(
          api.util.updateQueryData('runTests', run, (cached) =>
            all.reduce((tests, { batch, of, now }) => {
              const next = applyEvent(tests, batch, { of, asked: attempt, now })
              stale ||= next.stale
              return next.tests
            }, cached),
          ),
        )
        if (stale)
          void dispatch(api.endpoints.runTests.initiate(run, { forceRefetch: true, subscribe: false }))
      })
      held.current = batches
      return () => {
        held.current = null
        batches.stop()
      }
    },
    [dispatch, repo, id, attempt],
  )
  return (sent) => held.current?.add(sent)
}

/** A newer report of a run, with every part that says the same as before kept as it was, so that only what changed is drawn. */
export const takeView = (held: RunView, sent: RunView): RunView =>
  sent.rev > held.rev ? copyWithStructuralSharing(held, sent) : held

export const useLiveRun = (key: RunKey): LiveState => {
  const dispatch = useAppDispatch()
  const { repo, id, attempt } = key
  const take = useLiveTests(key)
  return useStream(currentTransport().stream({ repo, id, attempt }), (e) => {
    if (e.type === 'run.tests') {
      const batch = readBatch(e.data)
      if (batch) take({ batch, of: e.run?.attempt ?? 0, now: Date.now() })
      return
    }
    if (e.type !== 'run.view' && e.type !== 'run.completed') return
    if (!isRunView(e.data)) return
    const view = e.data
    if (!viewOfAttempt(view, attempt)) return
    dispatch(
      api.util.updateQueryData('run', { repo, id, attempt }, (cached) =>
        takeView(original(cached) ?? cached, view),
      ),
    )
  })
}
