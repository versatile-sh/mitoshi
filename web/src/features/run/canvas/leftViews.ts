import { onPlace } from '../../../app/address'
import { entryKey } from '../../../app/scroll'

const MOST = 50

/** How the pictures of runs were left, by the entry of the history they stood in: back and forward find one as it was, a new entry starts afresh. */
export type LeftViews<T> = {
  /** How this picture was left at the entry that is open now. */
  recall: (picture: string) => T | undefined
  /** Keeps what `now` says of this picture whenever the reader goes on to another entry. Returns how to stop. */
  watch: (picture: string, now: () => T | undefined) => () => void
}

/** The run whose picture this surface shows. */
export const pictureOf = (host: HTMLElement): string =>
  host.closest<HTMLElement>('[data-context-run]')?.dataset.contextRun ?? ''

/** The history: the key of its open entry, and a call at each change of the address. */
export type Entries = { key: () => string; onChange: (hear: () => void) => () => void }

export const createLeftViews = <T>(
  { key, onChange }: Entries = { key: entryKey, onChange: onPlace },
): LeftViews<T> => {
  const left = new Map<string, { picture: string; as: T }>()
  return {
    recall: (picture) => {
      const found = left.get(key())
      return found?.picture === picture ? found.as : undefined
    },
    watch: (picture, now) => {
      let at = key()
      return onChange(() => {
        const next = key()
        if (next === at) return
        const as = now()
        left.delete(at)
        if (as !== undefined) left.set(at, { picture, as })
        const [oldest] = left.keys()
        if (left.size > MOST && oldest !== undefined) left.delete(oldest)
        at = next
      })
    },
  }
}
