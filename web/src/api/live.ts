import { original } from '@reduxjs/toolkit'
import { copyWithStructuralSharing } from '@reduxjs/toolkit/query'
import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { useAppDispatch } from '../app/hooks'
import type { AppDispatch } from '../app/store'
import { setLive } from '../app/uiSlice'
import { pageTime } from '../lib/now'
import { lookForVersion } from '../app/version'
import { isRunSummaries, isRunView } from '../model/guards'
import { applyEvent } from '../features/livetests/derive'
import { readBatch, type TestBatch } from '../features/livetests/types'
import { gather, type Gather } from '../lib/gather'
import { underWorkflow } from '../lib/workflow'
import type { LiveEvent, RunSummary, RunView } from '../model/types'
import { hearNews, readAgain } from './answers'
import { api, currentTransport, type RunKey } from './api'
import { openStream, type LiveState } from './stream'

const useStream = (
  url: string | null,
  accept: (e: LiveEvent) => void,
  brings: (address: string) => boolean = () => false,
): LiveState => {
  const dispatch = useAppDispatch()
  const [state, setState] = useState<LiveState>(url === null ? 'static' : 'connecting')
  const onEvent = useEffectEvent(accept)
  const isBrought = useEffectEvent(brings)
  useEffect(
    function syncEventStream() {
      const news = hearNews(dispatch, (address) => isBrought(address))
      const stop = openStream(url, {
        onEvent: (e) => {
          if (!news.take(e)) onEvent(e)
        },
        onState: (s) => {
          setState(s)
          dispatch(setLive({ state: s, at: pageTime() }))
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

/** Shows the runs of `repo` that the stream brought, and shows them again after an answer that is on its way, which may be older. */
export const showRuns =
  (repo: string, runs: readonly RunSummary[]) =>
  (dispatch: AppDispatch): void => {
    const rows = runs.map(underWorkflow)
    const asked = dispatch(api.util.getRunningQueryThunk('runs', { repo }))
    const show = (): void => void dispatch(api.util.upsertQueryData('runs', { repo }, rows))
    show()
    void asked?.then(show)
  }

export const useLiveRuns = (repo: string): LiveState => {
  const dispatch = useAppDispatch()
  return useStream(currentTransport().stream({ repo }), (e) => {
    if (e.type === 'runs' && isRunSummaries(e.data)) dispatch(showRuns(repo, e.data))
  })
}

/** Whether a streamed view belongs to the attempt the page shows; attempt 0 follows the latest. */
export const viewOfAttempt = (view: { run: { attempt: number } }, attempt: number): boolean =>
  attempt === 0 || view.run.attempt === attempt

/** A batch of live tests of attempt `of` of a run, received at `now`. */
export type SentTests = { batch: TestBatch; of: number; now: number }

/** Adds the test batches that the stream brought to the tests of `run`, and adds them again to an answer that is on its way, which may be older. */
export const showTests =
  (run: RunKey, sent: readonly SentTests[]) =>
  (dispatch: AppDispatch): void => {
    const show = (): void => {
      let stale = false
      dispatch(
        api.util.updateQueryData('runTests', run, (cached) =>
          sent.reduce((tests, { batch, of, now }) => {
            const next = applyEvent(tests, batch, { of, asked: run.attempt, now })
            stale ||= next.stale
            return next.tests
          }, cached),
        ),
      )
      if (stale) void dispatch(api.endpoints.runTests.initiate(run, { forceRefetch: true, subscribe: false }))
    }
    const asked = dispatch(api.util.getRunningQueryThunk('runTests', run))
    show()
    void asked?.then(show)
  }

const TESTS_MS = 1000

/** Puts the live test batches of a run into its cache, at most once a second however many machines send them. */
const useLiveTests = ({ repo, id, attempt }: RunKey): ((sent: SentTests) => void) => {
  const dispatch = useAppDispatch()
  const held = useRef<Gather<SentTests> | null>(null)
  useEffect(
    function takeBatches() {
      const run = { repo, id, attempt }
      const batches = gather<SentTests>(TESTS_MS, (all) => dispatch(showTests(run, all)))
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

/** Shows a report of `run` that the stream brought, and shows it again after an answer that is on its way, which may be older. */
export const showView =
  (run: RunKey, view: RunView) =>
  (dispatch: AppDispatch): void => {
    const show = (): void =>
      void dispatch(
        api.util.updateQueryData('run', run, (cached) => takeView(original(cached) ?? cached, view)),
      )
    show()
    void dispatch(api.util.getRunningQueryThunk('run', run))?.then(show)
  }

/** Whether `address` asks for the report of the run that is open, which the stream of its page brings by itself. */
export const isReportOf = ({ repo, id, attempt }: RunKey, address: string): boolean => {
  const [path, query] = address.split('?')
  const asked = new URLSearchParams(query)
  return (
    path === 'run' &&
    asked.get('repo') === repo &&
    asked.get('id') === String(id) &&
    asked.get('attempt') === String(attempt)
  )
}

export const useLiveRun = (key: RunKey): LiveState => {
  const dispatch = useAppDispatch()
  const { repo, id, attempt } = key
  const take = useLiveTests(key)
  const accept = (e: LiveEvent): void => {
    if (e.type === 'run.tests') {
      const batch = readBatch(e.data)
      if (batch) take({ batch, of: e.run?.attempt ?? 0, now: pageTime() })
      return
    }
    if (e.type !== 'run.view' && e.type !== 'run.completed') return
    if (isRunView(e.data) && viewOfAttempt(e.data, attempt)) dispatch(showView({ repo, id, attempt }, e.data))
  }
  return useStream(currentTransport().stream({ repo, id, attempt }), accept, (address) =>
    isReportOf(key, address),
  )
}
