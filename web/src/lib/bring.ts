import { again } from './again'
import { isChunkError } from './chunkError'
import { createExternalStore } from './externalStore'

/** A piece of the app that never arrived: its file when the browser names it, and whether somebody waits for it. */
export type Lost = { file: string | null; wanted: boolean }

/** The piece that never arrived. A browser asks for a script only once, so the page on screen cannot get it any more; one that loads anew can. */
export const lostStore = createExternalStore<Lost | null>(null)

const STYLES = /Unable to preload CSS/i
const FILE = /(?:https?:\/)?\/\S+\.(?:js|css)\b/

type Got<M> = { here: M } | { lost: Error }

const lostOf = (e: unknown): { lost: Error } => ({ lost: e instanceof Error ? e : new Error(String(e)) })

/** Loads a piece of the app that comes late: its styles are asked for again when the connection drops, a script that is lost goes to `lostStore`; `wanted` says whether somebody waits for it. */
export const bring = async <M>(load: () => Promise<M>, wanted = true): Promise<M> => {
  const got = await again<Got<M>>(
    () => load().then((here) => ({ here }), lostOf),
    (g) => 'lost' in g && STYLES.test(g.lost.message),
  )
  if ('here' in got) return got.here
  const { lost } = got
  if (isChunkError(lost))
    lostStore.update((l) => (l?.wanted ? l : { file: FILE.exec(lost.message)?.[0] ?? null, wanted }))
  throw lost
}
