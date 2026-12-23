import { onPlace, pathOf, place } from '../../../app/address'
import { entryKey } from '../../../app/scroll'

const MOST = 50

/** How the pictures of runs were left, by the entry of the history they stood in: back and forward find one as it was. A new entry of the same page finds it as it was left last, so that a switch to another view and back changes nothing; any other page starts afresh. */
export type LeftViews<T> = {
  /** How this picture was left at the entry that is open now, or last on this page. */
  recall: (picture: string) => T | undefined
  /** Keeps what `now` says of this picture whenever the reader goes on to another entry. Returns how to stop. */
  watch: (picture: string, now: () => T | undefined) => () => void
}

/** The run whose picture this surface shows. */
export const pictureOf = (host: HTMLElement): string =>
  host.closest<HTMLElement>('[data-context-run]')?.dataset.contextRun ?? ''

/** The history: the key of its open entry, the page that entry shows, and a call at each change of the address. */
export type Entries = {
  key: () => string
  page: () => string
  onChange: (hear: () => void) => () => void
}

const ofTheApp: Entries = { key: entryKey, page: () => pathOf(place()), onChange: onPlace }

export const createLeftViews = <T>({ key, page, onChange }: Entries = ofTheApp): LeftViews<T> => {
  type Kept = { picture: string; as: T | undefined }
  const left = new Map<string, Kept>()
  let last: Kept | undefined
  let on: string | undefined
  const forgetOtherPages = (): void => {
    const there = page()
    if (there !== on) last = undefined
    on = there
  }
  onChange(forgetOtherPages)
  return {
    recall: (picture) => {
      forgetOtherPages()
      const found = left.get(key()) ?? last
      return found?.picture === picture ? found.as : undefined
    },
    watch: (picture, now) => {
      let at = key()
      let from = page()
      return onChange(() => {
        const next = key()
        const there = page()
        if (next !== at) {
          const kept = { picture, as: now() }
          left.delete(at)
          left.set(at, kept)
          const [oldest] = left.keys()
          if (left.size > MOST && oldest !== undefined) left.delete(oldest)
          if (there === from) last = kept
        }
        at = next
        from = there
      })
    },
  }
}
