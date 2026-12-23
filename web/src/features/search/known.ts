import { own } from '../../lib/own'
import { isRecord } from '../../lib/record'
import { isRunSummary, isRunView } from '../../model/guards'
import type { RunView } from '../../model/types'
import { readCapabilities, type Capabilities } from '../actions/types'
import type { Origin } from '../context/addresses'
import type { Queries, RunFacts } from '../context/held'
import type { Follow } from '../follow/types'
import type { PrSummary } from '../prs/types'

/** A run from a list or from its own page. */
export type KnownRun = RunFacts & Origin & { actor?: string | undefined }

/** What the app has read, each thing once and the newest first. `follows` is null while nobody has asked for them, and `files` has the paths that a pull request changes, by its `repo#number`. */
export type Known = {
  runs: KnownRun[]
  views: RunView[]
  prs: PrSummary[]
  health: ReadonlyMap<string, string>
  follows: readonly Follow[] | null
  caps: ReadonlyMap<string, Capabilities>
  files: ReadonlyMap<string, readonly string[]>
}

/** What the app knows before it has read anything. */
export const emptyKnown = (): Known => ({
  runs: [],
  views: [],
  prs: [],
  health: new Map(),
  follows: null,
  caps: new Map(),
  files: new Map(),
})

type Rows = (data: unknown) => readonly unknown[]

const rows: Rows = (data) => (Array.isArray(data) ? data : [])

const at = (data: unknown, key: string): unknown => (isRecord(data) ? data[key] : undefined)

const runsIn: Readonly<Record<string, Rows>> = {
  runs: rows,
  runsPage: (data) => rows(at(data, 'runs')),
  fleet: (data) => rows(at(data, 'runs')),
  overview: (data) => rows(at(data, 'repos')).map((card) => at(card, 'last_run')),
  pr: (data) => rows(at(data, 'runs')),
  prRuns: (data) => rows(at(data, 'commits')).flatMap((commit) => rows(at(commit, 'runs'))),
}

const prsIn: Readonly<Record<string, Rows>> = {
  prs: rows,
  openPrs: (data) => rows(at(data, 'prs')),
  prsPage: (data) => rows(at(data, 'prs')),
  pr: (data) => [at(data, 'pr')],
}

const isPr = (v: unknown): v is PrSummary =>
  isRecord(v) &&
  typeof v['repo'] === 'string' &&
  typeof v['number'] === 'number' &&
  typeof v['title'] === 'string' &&
  typeof v['branch'] === 'string'

const pathsIn = (data: unknown): string[] =>
  rows(at(data, 'files')).flatMap((file) => {
    const path = at(file, 'filename')
    return typeof path === 'string' ? [path] : []
  })

const isFollow = (v: unknown): v is Follow =>
  isRecord(v) && typeof v['repo'] === 'string' && typeof v['id'] === 'number' && Array.isArray(v['sinks'])

const isOver = (run: KnownRun): number => Number(run.status === 'completed')

const isNewer = (run: KnownRun, than: KnownRun): boolean =>
  run.attempt > than.attempt || (run.attempt === than.attempt && isOver(run) > isOver(than))

const byDate = (a: string, b: string): number => (a < b ? 1 : a > b ? -1 : 0)

/** Reads the cache once, so that the search can list what is there without asking anybody. */
export const knownIn = (queries: Queries): Known => {
  const runs = new Map<string, KnownRun>()
  const prs = new Map<string, PrSummary>()
  const views = new Map<string, RunView>()
  const health = new Map<string, string>()
  const caps = new Map<string, Capabilities>()
  const files = new Map<string, string[]>()
  let follows: Follow[] | null = null
  const addRun = (run: KnownRun): void => {
    const key = `${run.repo}#${run.id}`
    const before = runs.get(key)
    if (!before || isNewer(run, before)) runs.set(key, run)
  }
  for (const query of Object.values(queries)) {
    if (query?.endpointName === undefined || query.data === undefined) continue
    const { endpointName: name, data } = query
    for (const run of own(runsIn, name)?.(data) ?? []) if (isRunSummary(run)) addRun(run)
    for (const pr of own(prsIn, name)?.(data) ?? []) {
      if (!isPr(pr)) continue
      const key = `${pr.repo}#${pr.number}`
      const before = prs.get(key)
      if (!before || pr.updated_at > before.updated_at) prs.set(key, pr)
    }
    if (name === 'run' && isRunView(data)) {
      views.set(`${data.run.repo}#${data.run.id}/${data.run.attempt}`, data)
      addRun(data.run)
    }
    if (name === 'overview')
      for (const card of rows(at(data, 'repos'))) {
        const repo = at(card, 'repo')
        const state = at(card, 'health')
        if (typeof repo === 'string' && typeof state === 'string') health.set(repo, state)
      }
    if (name === 'follows') follows = rows(at(data, 'follows')).filter(isFollow)
    if (name === 'prFiles') {
      const { originalArgs: of } = query
      files.set(`${String(at(of, 'repo'))}#${String(at(of, 'number'))}`, pathsIn(data))
    }
    if (name === 'githubActions') {
      const repo = at(query.originalArgs, 'repo')
      if (typeof repo === 'string') caps.set(repo, readCapabilities(data))
    }
  }
  return {
    runs: [...runs.values()].toSorted((a, b) => byDate(a.created_at, b.created_at)),
    views: [...views.values()].toSorted((a, b) => byDate(a.run.created_at, b.run.created_at)),
    prs: [...prs.values()].toSorted((a, b) => byDate(a.updated_at, b.updated_at)),
    health,
    follows,
    caps,
    files,
  }
}

/** Whether somebody follows a run; undefined while that was not read. */
export const followOf = (
  known: Known,
  { repo, id }: { repo: string; id: number },
): Follow | null | undefined =>
  known.follows === null ? undefined : (known.follows.find((f) => f.repo === repo && f.id === id) ?? null)
