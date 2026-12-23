import { lineKey } from './derive'
import type { LogLine } from './types'

/** A line and the name it keeps in its list while other lines come and go. */
export type Entry = { id: string; line: LogLine }

/** The lines newest first, each under a name of its own: the second of two that are alike is numbered. */
export const entriesOf = (lines: readonly LogLine[]): Entry[] => {
  const seen = new Map<string, number>()
  return lines
    .map((line) => ({ at: Date.parse(line.t), line }))
    .toSorted((a, b) => b.at - a.at)
    .map(({ line }) => {
      const key = lineKey(line)
      const before = seen.get(key) ?? 0
      seen.set(key, before + 1)
      return { id: before === 0 ? key : `${key}|${before}`, line }
    })
}

export const entryId = (e: Entry): string => e.id
