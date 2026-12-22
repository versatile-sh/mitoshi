import type { Tone } from './strip'

export type LineTone = Tone | 'wait' | 'left'

/** A part of the thin line of one job, in pixels from the left. */
export type LinePart = { tone: LineTone; x: number; width: number }

const order: readonly LineTone[] = ['wait', 'left', 'idle', 'work', 'part', 'hit', 'live', 'miss', 'fail']

const round = (n: number): number => Math.round(n * 10) / 10

/** The jobs of a matrix as thin lines under each other, one path for each colour, so that hundreds of them cost as much to draw as one; a failure comes last and lies on top. */
export const linePaths = (jobs: readonly (readonly LinePart[])[], pitch: number): [LineTone, string][] => {
  const paths = new Map<LineTone, string[]>()
  jobs.forEach((parts, i) => {
    const y = round((i + 0.5) * pitch)
    for (const p of parts) {
      const path = paths.get(p.tone) ?? []
      path.push(`M${round(p.x)} ${y}h${round(p.width)}`)
      paths.set(p.tone, path)
    }
  })
  return order.flatMap((tone) => {
    const path = paths.get(tone)
    return path ? [[tone, path.join('')] as [LineTone, string]] : []
  })
}
