import { whenIdle } from '../lib/idle'
import type { Loaded } from '../lib/part'
import { isRecord } from '../lib/record'
import { place } from './address'
import { codeAhead } from './pages'
import { parseRoute } from './route'

const nothing = (): void => undefined

const AT_ONCE = 8

const savesData = (): boolean => {
  const line: unknown = 'connection' in navigator ? navigator.connection : null
  return isRecord(line) && line['saveData'] === true
}

/** Brings the code that is not here yet, a few pieces each time the browser is idle and the nearest to the page on screen first, so that no tab and no page waits for it at the click; together, since every stylesheet that arrives alone styles the whole page again. Not for a reader whose browser saves data. Returns how to stop. */
export const warmWhileIdle = (ahead: (at: string) => Loaded[] = (at) => codeAhead(parseRoute(at))) => {
  const asked = new Set<Loaded>()
  let stop = nothing
  let over = savesData()
  const wait = (): void => {
    if (!over) stop = whenIdle(step)
  }
  const step = (): void => {
    const next = ahead(place())
      .filter((p) => !p.isWarm() && !asked.has(p))
      .slice(0, AT_ONCE)
    if (next.length === 0) return
    for (const p of next) asked.add(p)
    void Promise.allSettled(next.map((p) => p.warm())).then(wait)
  }
  wait()
  return (): void => {
    over = true
    stop()
  }
}
