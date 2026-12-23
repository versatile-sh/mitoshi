import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { useAppDispatch } from '../app/hooks'
import { setLive } from '../app/uiSlice'
import { isLiveEvent, isRunSummaries, isRunView } from '../model/guards'
import { applyEvent } from '../features/livetests/derive'
import { readBatch, type TestBatch } from '../features/livetests/types'
import { gather, type Gather } from '../lib/gather'
import { underWorkflow } from '../lib/workflow'
import type { LiveEvent } from '../model/types'
import { api, currentTransport, type RunKey } from './api'

export type LiveState = 'connecting' | 'live' | 'retrying' | 'static'

const subscribe = (
  url: string | null,
  onEvent: (e: LiveEvent) => void,
  onState: (s: LiveState) => void,
  onReconnect: () => void,
): (() => void) => {
  if (!url) {
    onState('static')
    return () => {}
  }
  const es = new EventSource(url)
  onState('connecting')
  let dropped = false
  const open = () => {
    onState('live')
    if (dropped) onReconnect()
    dropped = false
  }
  const fail = () => {
    dropped = true
    onState(es.readyState === EventSource.CLOSED ? 'static' : 'retrying')
  }
  const message = (m: MessageEvent<string>) => {
    try {
      const e: unknown = JSON.parse(m.data)
      if (isLiveEvent(e)) onEvent(e)
    } catch {
      return
    }
  }
  es.addEventListener('open', open)
  es.addEventListener('error', fail)
  es.addEventListener('message', message)
  return () => {
    es.removeEventListener('open', open)
    es.removeEventListener('error', fail)
    es.removeEventListener('message', message)
    es.close()
  }
}

const useStream = (url: string | null, accept: (e: LiveEvent) => void): LiveState => {
  const dispatch = useAppDispatch()
  const [state, setState] = useState<LiveState>(url === null ? 'static' : 'connecting')
  const onEvent = useEffectEvent((e: LiveEvent) => {
    if (e.type === 'follows') void dispatch(api.util.invalidateTags(['Follows']))
    else accept(e)
  })
  const onReconnect = useEffectEvent(() => {
    void dispatch(api.util.invalidateTags(['Live']))
  })
  useEffect(
    function syncEventStream() {
      const stop = subscribe(
        url,
        onEvent,
        (s) => {
          setState(s)
          dispatch(setLive({ state: s, at: Date.now() }))
        },
        onReconnect,
      )
      return () => {
        stop()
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
        view.rev > cached.rev ? view : cached,
      ),
    )
  })
}
