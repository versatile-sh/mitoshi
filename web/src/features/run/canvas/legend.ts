import type { Prefs } from '../../../lib/prefs'
import type { Piece, Tone } from './strip'

export type LegendKey = Tone | 'left' | 'wait' | 'crit' | 'now'

/** Every mark of the canvas and of the timeline in words, in the order a legend lists them. */
export const legendText: readonly (readonly [LegendKey, string])[] = [
  ['work', 'Your work'],
  ['idle', 'Setup'],
  ['hit', 'Cache hit'],
  ['part', 'Partial hit'],
  ['miss', 'Cache miss'],
  ['fail', 'Failed'],
  ['live', 'Running'],
  ['left', 'Still expected'],
  ['wait', 'Waiting'],
  ['crit', 'Longest path'],
  ['now', 'Now'],
]

/** What a press on the button of the hits leaves chosen: the same while there is none to show or to hide. */
export const afterPress = (now: Prefs['cacheHits'], count: number | null): Prefs['cacheHits'] => {
  if (count === 0) return now
  return now === 'shown' ? 'hidden' : 'shown'
}

/** The marks that are on screen, so that a legend never explains what nobody sees. */
export const marksOf = (pieces: Iterable<Piece>, more: readonly LegendKey[] = []): LegendKey[] => {
  const seen = new Set<LegendKey>(more)
  for (const p of pieces) seen.add(p.tone)
  return legendText.flatMap(([key]) => (seen.has(key) ? [key] : []))
}
