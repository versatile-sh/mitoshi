import { isLiveEvent } from '../model/guards'
import type { LiveEvent } from '../model/types'

export type LiveState = 'connecting' | 'live' | 'retrying' | 'static'

export type StreamHandlers = {
  onEvent: (e: LiveEvent) => void
  onState?: (s: LiveState) => void
  onReconnect: () => void
}

/** Opens a live stream of the server and returns what closes it; without an address there is none, as in the demo. */
export const openStream = (
  url: string | null,
  { onEvent, onState, onReconnect }: StreamHandlers,
): (() => void) => {
  if (!url) {
    onState?.('static')
    return () => {}
  }
  const es = new EventSource(url)
  onState?.('connecting')
  let dropped = false
  const open = () => {
    onState?.('live')
    if (dropped) onReconnect()
    dropped = false
  }
  const fail = () => {
    dropped = true
    onState?.(es.readyState === EventSource.CLOSED ? 'static' : 'retrying')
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
