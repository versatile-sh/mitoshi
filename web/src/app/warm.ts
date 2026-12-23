import { whenIdle } from '../lib/idle'
import type { Loaded } from '../lib/part'
import { isRecord } from '../lib/record'
import { place } from './address'
import { codeAhead } from './pages'
import { parseRoute } from './route'

const nothing = (): void => undefined

const savesData = (): boolean => {
  const line: unknown = 'connection' in navigator ? navigator.connection : null
  return isRecord(line) && line['saveData'] === true
}

/** Brings the code that is not here yet, one piece each time the browser is idle and the nearest to the page on screen first, so that no tab and no page waits for it at the click; not for a reader whose browser saves data. Returns how to stop. */
export const warmWhileIdle = (ahead: (hash: string) => Loaded[] = (hash) => codeAhead(parseRoute(hash))) => {
  const asked = new Set<Loaded>()
  let stop = nothing
  let over = savesData()
  const wait = (): void => {
    if (!over) stop = whenIdle(step)
  }
  const step = (): void => {
    const next = ahead(place()).find((p) => !p.isWarm() && !asked.has(p))
    if (!next) return
    asked.add(next)
    void next.warm().then(wait, wait)
  }
  wait()
  return (): void => {
    over = true
    stop()
  }
}
