import type { RefObject } from 'react'
import { useRows } from './rows'

/** Glides the children of a list to their new place when `keys` change: a row that stays moves there, a new one fades in and one that left fades out.
 * Rows are told apart by their element, so give each a React key. */
export const useFlip = (list: RefObject<HTMLElement | null>, keys: readonly string[]): void =>
  useRows(() => list.current, keys.join('\n'))
