import { asRecord, list, num, numOrNull, str, texts, type Json } from '../../model/read'

/** Counts of tests by their final result. */
export type SuiteTotals = {
  tests: number
  passed: number
  failed: number
  flaky: number
  skipped: number
  not_run: number
}

/** A failed or flaky test of a suite that may still run; without a `title` it is a spec file that failed as a whole. */
export type SuiteTest = {
  spec: string
  project: string
  title: string[]
  outcome: 'failed' | 'flaky'
  duration_ms: number | null
  retries: number | null
  from_attempt: number
  at: string
}

/** What a browser suite adds to the live counters of its job; docs/CONTRACT.md explains each field. */
export type Suite = {
  shard: number
  shards: number
  together: boolean
  ended: boolean
  status: string
  not_run: number
  carried: number
  specs: number
  specs_only: number
  tests: SuiteTotals
  trouble: SuiteTest[]
  trouble_more: number
}

const totals = (v: unknown): SuiteTotals => {
  const o = asRecord(v)
  return {
    tests: num(o['tests']),
    passed: num(o['passed']),
    failed: num(o['failed']),
    flaky: num(o['flaky']),
    skipped: num(o['skipped']),
    not_run: num(o['not_run']),
  }
}

const trouble = (o: Json): SuiteTest => ({
  spec: str(o['spec']),
  project: str(o['project']),
  title: texts(o['title']),
  outcome: o['outcome'] === 'flaky' ? 'flaky' : 'failed',
  duration_ms: numOrNull(o['duration_ms']),
  retries: numOrNull(o['retries']),
  from_attempt: num(o['from_attempt']),
  at: str(o['at']),
})

/** Reads the state of a browser suite, or null for a job whose tests are not one. */
export const readSuite = (v: unknown): Suite | null => {
  if (v === null || v === undefined) return null
  const o = asRecord(v)
  return {
    shard: num(o['shard']),
    shards: num(o['shards']),
    together: o['together'] === true,
    ended: o['ended'] === true,
    status: str(o['status']),
    not_run: num(o['not_run']),
    carried: num(o['carried']),
    specs: num(o['specs']),
    specs_only: num(o['specs_only']),
    tests: totals(o['tests']),
    trouble: list(o['trouble']).map(trouble),
    trouble_more: num(o['trouble_more']),
  }
}
