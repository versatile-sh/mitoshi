import { useEffect, useState } from 'react'
import { useAppDispatch } from '../app/hooks'
import { setLive } from '../app/uiSlice'
import { isLiveEvent, isRunSummaries, isRunView } from '../model/guards'
import type { LiveEvent } from '../model/types'
import { api, currentTransport, type RunKey } from './api'

export type LiveState = 'connecting' | 'live' | 'retrying' | 'static'

const subscribe = (
  url: string | null,
  onEvent: (e: LiveEvent) => void,
  onState: (s: LiveState) => void,
): (() => void) => {
  if (!url) {
    onState('static')
    return () => {}
  }
  const es = new EventSource(url)
  onState('connecting')
  const open = () => onState('live')
  const fail = () => onState(es.readyState === EventSource.CLOSED ? 'static' : 'retrying')
  const message = (m: MessageEvent<string>) => {
    try {
      const e: unknown = JSON.parse(m.data)
      if (isLiveEvent(e)) onEvent(e)
    } catch {
      onState('retrying')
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

export const useLiveRuns = (repo: string): LiveState => {
  const dispatch = useAppDispatch()
  const [state, setState] = useState<LiveState>('connecting')
  useEffect(() => {
    const stop = subscribe(
      currentTransport().stream({ repo }),
      (e) => {
        if (e.type !== 'runs' || !isRunSummaries(e.data)) return
        void dispatch(api.util.upsertQueryData('runs', { repo }, e.data))
      },
      (s) => {
        setState(s)
        dispatch(setLive({ state: s, at: Date.now() }))
      },
    )
    return () => {
      stop()
      dispatch(setLive({ state: 'connecting', at: null }))
    }
  }, [dispatch, repo])
  return state
}

export const useLiveRun = (key: RunKey): LiveState => {
  const dispatch = useAppDispatch()
  const [state, setState] = useState<LiveState>('connecting')
  const { repo, id, attempt } = key
  useEffect(() => {
    const stop = subscribe(
      currentTransport().stream({ repo, id, attempt }),
      (e) => {
        if (e.type !== 'run.view' && e.type !== 'run.completed') return
        if (!isRunView(e.data)) return
        void dispatch(api.util.upsertQueryData('run', { repo, id, attempt }, e.data))
      },
      (s) => {
        setState(s)
        dispatch(setLive({ state: s, at: Date.now() }))
      },
    )
    return () => {
      stop()
      dispatch(setLive({ state: 'connecting', at: null }))
    }
  }, [dispatch, repo, id, attempt])
  return state
}
