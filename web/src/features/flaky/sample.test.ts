import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vite-plus/test'
import sample from '../../../public/demo/flaky.json'
import runsOfShop from '../../../public/demo/fleet/web-shop/runs.json'
import runs from '../../../public/demo/runs.json'
import { commitsOf, observationsOf } from './derive'
import { readFlaky, readFlakyHistory, type FlakyHistory, type FlakyTest } from './types'

const HISTORIES = join(import.meta.dirname, '../../../public/demo/flaky/history')

const historyOf = (test: FlakyTest): FlakyHistory => {
  const file = test.name.replace(/[^A-Za-z0-9]+/g, '-').replace(/^-|-$/g, '')
  return readFlakyHistory(JSON.parse(readFileSync(join(HISTORIES, `${file}.json`), 'utf8')))
}

const rowsOf = (body: unknown): FlakyTest[] => {
  const { tests, quarantined } = readFlaky(body)
  return tests.concat(quarantined)
}

const rows = rowsOf(sample)

const ofEach = import.meta.glob<unknown>('../../../public/demo/flaky/*.json', {
  eager: true,
  import: 'default',
})

const known = new Map([...runs, ...runsOfShop].map((r) => [r.id, r]))

describe('the sample of the flaky tests', () => {
  it('has in the list of all repositories what the list of each one has', () => {
    const each = Object.values(ofEach).flatMap(rowsOf)
    expect(new Set(each.map((t) => t.repo)).size).toBeGreaterThan(1)
    expect(new Set(each)).toEqual(new Set(rows))
    expect(each).toHaveLength(rows.length)
  })

  it.each(rows)('opens $name with the runs its row counts', (test) => {
    const { observations } = historyOf(test)
    const seen = observationsOf(test, observations)
    const commits = commitsOf(seen)
    expect(seen).toHaveLength(test.runs)
    expect(commits).toHaveLength(test.shas)
    expect(commits.filter((c) => c.flip)).toHaveLength(test.flips)
    expect(seen[0]?.at).toBe(test.last_seen)
    expect(seen.find((o) => o.flip)?.at).toBe(test.last_flip)
  })

  it.each(rows)('says of each run of $name what the list of runs says', (test) => {
    for (const { run_id, attempt, run_number, workflow, branch, sha, at } of historyOf(test).observations)
      expect({ attempt, run_number, workflow, branch, sha, at }).toEqual({
        attempt: known.get(run_id)?.attempt,
        run_number: known.get(run_id)?.number,
        workflow: known.get(run_id)?.workflow,
        branch: known.get(run_id)?.branch,
        sha: known.get(run_id)?.sha,
        at: known.get(run_id)?.created_at,
      })
  })
})
