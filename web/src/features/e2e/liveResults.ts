import type { Suite, SuiteTest } from '../livetests/suite'
import type { JobTests, TestResult } from '../livetests/types'
import type { MachineReport, UnsentSpec } from './machines'
import type { E2EReport, E2ETest, Outcome } from './types'

/** The live tests of a job that runs a browser suite. */
export type SuiteJob = JobTests & { suite: Suite }

/** A failed or flaky test under its spec; `test` is its id once the report of its machine has it, and `pictures` is null until then, because only a report knows them. */
export type LiveTrouble = {
  key: string
  title_path: string[]
  project: string
  outcome: 'failed' | 'flaky'
  duration_ms: number | null
  retries: number | null
  pictures: number | null
  test: string | null
}

/** A spec file that ended, with its failed and flaky tests; `whole` says that it failed without a failed test, and `job` is 0 when only a report tells of it. */
export type LiveSpec = {
  key: string
  job: number
  spec: string
  machine: string
  outcome: Outcome
  whole: boolean
  duration_ms: number | null
  at: number | null
  from_attempt: number
  tests: LiveTrouble[]
}

/** A failed or flaky test of a report that arrived, with the moment it ended. */
export type Found = { test: E2ETest; at: number | null }

/** An instant in milliseconds, or null for one that is absent or was never set. */
export const momentOf = (iso: string | null | undefined): number | null => {
  const at = Date.parse(iso ?? '')
  return at > 0 ? at : null
}

/** Whether two names mean one file, also when one of them starts from another folder. */
export const sameFile = (a: string, b: string): boolean =>
  a === b || a.endsWith(`/${b}`) || b.endsWith(`/${a}`)

const outcomeOf: Record<TestResult['outcome'], Outcome> = { pass: 'passed', fail: 'failed', skip: 'not_run' }

const blank = (spec: string, machine: string, key: string | number, at: number | null): LiveSpec => ({
  key: `${key}|${spec}`,
  job: typeof key === 'number' ? key : 0,
  spec,
  machine,
  outcome: 'passed',
  whole: false,
  duration_ms: null,
  at,
  from_attempt: 0,
  tests: [],
})

const endedSpecs = (job: SuiteJob, machine: string): Map<string, LiveSpec> => {
  const specs = new Map<string, LiveSpec>()
  for (const r of job.finished) {
    if (r.name !== '') continue
    specs.set(r.pkg, {
      ...blank(r.pkg, machine, job.job_id, momentOf(r.at)),
      outcome: outcomeOf[r.outcome],
      duration_ms: r.duration_s > 0 ? r.duration_s * 1000 : null,
      from_attempt: r.from_attempt,
    })
  }
  return specs
}

const titleKey = (titles: readonly string[]): string => titles.join('\u0000')

const NTH = / #\d+$/

const isSameTest = (
  live: Pick<SuiteTest, 'spec' | 'title' | 'project'>,
  title: string,
  t: E2ETest,
): boolean => {
  if (!sameFile(live.spec, t.spec)) return false
  if (live.title.length === 0) return t.title_path.length === 1 && sameFile(t.title_path[0] ?? '', live.spec)
  return title === titleKey(t.title_path) && (!live.project || live.project === t.project)
}

/** Takes the test of the report that a live row stands for. A name that a spec has twice is numbered, which a report that joins the repeats of a test does not do. */
const take = (found: Found[], live: SuiteTest): Found | undefined => {
  const title = titleKey(live.title)
  const exact = found.findIndex((f) => isSameTest(live, title, f.test))
  const at = exact >= 0 ? exact : found.findIndex((f) => isSameTest(live, title.replace(NTH, ''), f.test))
  return at < 0 ? undefined : found.splice(at, 1)[0]
}

const reportedTest = (t: E2ETest): LiveTrouble => ({
  key: t.id,
  title_path: t.title_path,
  project: t.project,
  outcome: t.outcome === 'flaky' ? 'flaky' : 'failed',
  duration_ms: t.duration_ms,
  retries: t.retries,
  pictures: t.pictures,
  test: t.id,
})

const liveTest = (t: SuiteTest): LiveTrouble => ({
  key: `${t.project}|${titleKey(t.title)}`,
  title_path: t.title,
  project: t.project,
  outcome: t.outcome,
  duration_ms: t.duration_ms,
  retries: t.retries,
  pictures: null,
  test: null,
})

const judged = (s: LiveSpec): LiveSpec => {
  if (s.whole || s.outcome === 'failed' || s.tests.some((t) => t.outcome === 'failed'))
    return { ...s, outcome: 'failed' }
  return s.tests.length > 0 ? { ...s, outcome: 'flaky' } : s
}

const under = (specs: Map<string, LiveSpec>, spec: string, make: () => LiveSpec): LiveSpec => {
  const have = specs.get(spec) ?? [...specs.values()].find((s) => sameFile(s.spec, spec))
  if (have) return have
  const fresh = make()
  specs.set(spec, fresh)
  return fresh
}

const addUnsent = (
  specs: Map<string, LiveSpec>,
  unsent: readonly UnsentSpec[],
  machine: string,
  key: string | number,
): void => {
  for (const u of unsent)
    under(specs, u.spec, () => ({
      ...blank(u.spec, machine, key, momentOf(u.at)),
      outcome: u.outcome,
      duration_ms: u.duration_ms,
      from_attempt: u.from_attempt,
    }))
}

/** The specs a job sent live, with those `unsent` that only its report has. A test that the report has as well becomes the one of the report, and a test with a result that the report `tells` in full but does not have is left out: the report names it in another way. */
export const specsOfJob = (
  job: SuiteJob,
  machine: string,
  reported: readonly Found[],
  tells: readonly LiveTrouble['outcome'][],
  unsent: readonly UnsentSpec[],
): LiveSpec[] => {
  const specs = endedSpecs(job, machine)
  const found = [...reported]
  const key = job.job_id
  addUnsent(specs, unsent, machine, key)
  for (const t of job.suite.trouble) {
    const hit = take(found, t)
    if (!hit && tells.includes(t.outcome) && t.title.length > 0) continue
    const spec = under(specs, t.spec, () => blank(t.spec, machine, key, momentOf(t.at)))
    if (hit) spec.tests.push(reportedTest(hit.test))
    else if (t.title.length > 0) spec.tests.push(liveTest(t))
    else spec.whole = true
  }
  for (const { test, at } of found)
    under(specs, test.spec, () => blank(test.spec, machine, key, at)).tests.push(reportedTest(test))
  return [...specs.values()].map(judged)
}

/** The specs that came live, with the tests that the report of the whole run has as well: they open there, and the rest stays as it came. */
export const openedIn = (specs: readonly LiveSpec[], tests: readonly E2ETest[]): LiveSpec[] => {
  const named = new Map<string, E2ETest[]>()
  for (const t of tests) {
    const title = titleKey(t.title_path)
    const same = named.get(title)
    if (same) same.push(t)
    else named.set(title, [t])
  }
  return specs.map((s) => ({
    ...s,
    tests: s.tests.map((t) => {
      const live = { spec: s.spec, title: t.title_path, project: t.project }
      const title = titleKey(t.title_path)
      const hit = [title, title.replace(NTH, '')]
        .flatMap((n) => named.get(n)?.filter((r) => isSameTest(live, n, r)) ?? [])
        .at(0)
      return hit ? { ...t, test: hit.id, pictures: hit.pictures } : t
    }),
  }))
}

/** The specs of a report that no job sent live. */
export const specsOfReport = (
  found: readonly Found[],
  machine: string,
  key: string,
  unsent: readonly UnsentSpec[],
): LiveSpec[] => {
  const specs = new Map<string, LiveSpec>()
  addUnsent(specs, unsent, machine, key)
  for (const { test, at } of found)
    under(specs, test.spec, () => blank(test.spec, machine, key, at)).tests.push(reportedTest(test))
  return [...specs.values()].map(judged)
}

/** The failed and flaky tests a machine reported, newest first, looked up in the report of the run. */
export const foundIn = (m: MachineReport, report: Pick<E2EReport, 'runs'>): Found[] => {
  const tests = new Map(
    report.runs
      .filter((r) => r.framework === m.framework)
      .flatMap((r) => r.tests.map((t) => [t.id, t] as const)),
  )
  return m.trouble.flatMap(({ test, at }) => {
    const t = tests.get(test)
    return t ? [{ test: t, at: momentOf(at) }] : []
  })
}

/** The job that sent a spec live, among those a machine of the report stands for. */
export const senderOf = (m: MachineReport, spec: string, suites: readonly SuiteJob[]): number | undefined => {
  const senders = suites.filter((s) => m.jobs.some((j) => j.job_id === s.job_id))
  if (senders.length < 2) return senders[0]?.job_id
  const sent = senders.find(
    (s) =>
      s.finished.some((r) => r.name === '' && sameFile(r.pkg, spec)) ||
      s.suite.trouble.some((t) => sameFile(t.spec, spec)),
  )
  return (sent ?? senders[0])?.job_id
}
