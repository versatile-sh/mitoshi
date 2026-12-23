import { describe, expect, it } from 'vite-plus/test'
import type { RunView } from '../../model/types'
import { onlyStep, parseLog } from '../joblog/parse'
import { isRoot } from './derive'
import { readDiagnosis } from './read'

const runs = import.meta.glob<unknown>('../../../public/demo/diagnosis*.json', {
  eager: true,
  import: 'default',
})

const logs = import.meta.glob<string>('../../../public/demo/logs/*.txt', {
  eager: true,
  import: 'default',
  query: '?raw',
})

const views = import.meta.glob<RunView>('../../../public/demo/run{,-live,-small}.json', {
  eager: true,
  import: 'default',
})

const jobs = new Map(Object.values(views).flatMap((v) => (v.jobs ?? []).map((j) => [j.id, j] as const)))

const lineOf = (job: number, line: number): string | undefined =>
  logs[`../../../public/demo/logs/${job}.txt`]?.split('\n')[line - 1]?.replace(/^\S+Z /, '')

/** What a line says, without its indent and without the name of the task that a task runner wrote in front of it. */
const said = (line: string): string => line.replace(/^\[[^[\]\s]+\] /, '').trim()

describe.each(Object.entries(runs))('the failures of the demo in %s', (_, body) => {
  const failures = readDiagnosis(body).failures ?? []

  it('point at a line of their log that their excerpt shows, or that names their failed test', () => {
    for (const f of failures) {
      const log = logs[`../../../public/demo/logs/${f.job_id}.txt`]
      if (!log || !f.log_line) continue
      const line = said(lineOf(f.job_id, f.log_line) ?? '')
      const shown = f.excerpt?.some((l) => said(l) === line) || (f.test && line.includes(f.test))
      expect(shown, `${f.id}: ${line}`).toBe(true)
    }
  })

  it('point at a line that the step they name wrote', () => {
    for (const f of failures) {
      const log = logs[`../../../public/demo/logs/${f.job_id}.txt`]
      if (!log || !f.log_line) continue
      const wrote = onlyStep(parseLog(log, jobs.get(f.job_id)?.step_views ?? []), f.step_number ?? 0)
      expect(
        wrote.lines.map((l) => l.n),
        f.id,
      ).toContain(f.log_line)
    }
  })

  it('come in the order of the server, and name only failures of this run as earlier ones', () => {
    const firstLater = failures.findIndex((f) => !isRoot(f))
    const roots = firstLater < 0 ? failures : failures.slice(0, firstLater)
    expect(roots.every(isRoot)).toBe(true)
    expect(failures.slice(roots.length).some(isRoot)).toBe(false)
    const known = new Set(failures.map((f) => f.id))
    expect(failures.flatMap((f) => f.upstream ?? []).filter((id) => !known.has(id))).toEqual([])
  })
})
