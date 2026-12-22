import type { Strip, Tone } from './strip'

export type LegendKey = Tone | 'wait' | 'crit'

/** Every mark of the canvas and of the timeline in words, in the order a legend lists them. */
export const legendText: readonly (readonly [LegendKey, string])[] = [
  ['work', 'Your work'],
  ['idle', 'Setup'],
  ['hit', 'Cache hit'],
  ['part', 'Partial hit'],
  ['miss', 'Cache miss'],
  ['fail', 'Failed'],
  ['live', 'Running'],
  ['wait', 'Waiting'],
  ['crit', 'Longest path'],
]

/** The marks that are on screen, so that a legend never explains what nobody sees. */
export const marksOf = (strips: Iterable<Strip>, more: readonly LegendKey[] = []): LegendKey[] => {
  const seen = new Set<LegendKey>(more)
  for (const s of strips) for (const p of s.pieces) seen.add(p.tone)
  return legendText.flatMap(([key]) => (seen.has(key) ? [key] : []))
}
