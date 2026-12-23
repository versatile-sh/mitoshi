import { firstLine, readable } from './derive'
import type { LogLine } from './types'

const SHAPE_MAX = 240

/** A line without what changes between two runs: times, sizes, ids and hashes become `*`. */
export const shapeOf = (text: string): string =>
  firstLine(readable(text))
    .head.slice(0, SHAPE_MAX)
    .replace(/\b[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\b/gi, '*')
    .replace(/\b(?=[a-f]*\d)[0-9a-f]{7,64}\b/gi, '*')
    .replace(/\d+(?:[.:,]\d+)*/g, '*')
    .replace(/\s+/g, ' ')
    .trim()

/** Lines that say the same thing; `sample` is the newest of them. */
export type Repeat = { key: string; sample: LogLine; lines: LogLine[]; repos: string[] }

/** The newest line of each job that wrote one of `lines`, given newest first. */
export const jobsOf = (lines: readonly LogLine[]): LogLine[] => {
  const seen = new Set<string>()
  return lines.filter((l) => {
    const job = `${l.repo}/${l.run_id}/${l.job}`
    return !seen.has(job) && seen.add(job)
  })
}

const ECHO = /^(?:error: )?process completed with exit code \*\.?$/i

const isEcho = (r: Repeat): boolean => ECHO.test(shapeOf(r.sample.text))

/** Groups lines, given newest first, by what they say; the most repeated group comes first and the exit code every failed step prints comes last. */
export const repeatsOf = (lines: readonly LogLine[]): Repeat[] => {
  const groups = new Map<string, LogLine[]>()
  for (const line of lines) {
    const shape = shapeOf(line.text)
    if (!shape) continue
    const key = `${line.level} ${shape}`
    const group = groups.get(key)
    if (group) group.push(line)
    else groups.set(key, [line])
  }
  return [...groups]
    .flatMap(([key, group]): Repeat[] => {
      const sample = group[0]
      return sample ? [{ key, sample, lines: group, repos: [...new Set(group.map((l) => l.repo))] }] : []
    })
    .toSorted(
      (a, b) =>
        Number(isEcho(a)) - Number(isEcho(b)) ||
        b.lines.length - a.lines.length ||
        Date.parse(b.sample.t) - Date.parse(a.sample.t),
    )
}
