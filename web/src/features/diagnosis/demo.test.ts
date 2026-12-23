import { describe, expect, it } from 'vite-plus/test'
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

const lineOf = (job: number, line: number): string | undefined =>
  logs[`../../../public/demo/logs/${job}.txt`]?.split('\n')[line - 1]?.replace(/^\S+Z /, '')

describe.each(Object.entries(runs))('the failures of the demo in %s', (_, body) => {
  const failures = readDiagnosis(body).failures ?? []

  it('point at a line of their log that their excerpt shows', () => {
    for (const f of failures) {
      const log = logs[`../../../public/demo/logs/${f.job_id}.txt`]
      if (!log || !f.log_line) continue
      expect(f.excerpt, f.id).toContain(lineOf(f.job_id, f.log_line))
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
