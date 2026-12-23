import { parseRoute } from '../../app/route'
import { isRecord } from '../../lib/record'
import { isRunSummary, isRunView } from '../../model/guards'
import type { JobView, Run, RunSummary, RunView, StepView } from '../../model/types'
import { readCapabilities, type Capabilities } from '../actions/types'
import type { E2ETest } from '../e2e/types'
import type { Follow } from '../follow/types'
import type { PrSummary } from '../prs/types'
import type { RunRoute } from '../run/tabs'
import { repoOfThing, type Origin } from './addresses'
import type { RunKey, Thing } from './target'

type Asked = { endpointName?: string; originalArgs?: unknown; data?: unknown }

/** What the store has read, as the api keeps it. */
export type Queries = Readonly<Record<string, Asked | undefined>>

type Fields = Record<string, unknown>

type Part = Extract<Thing, { job: number }>

/** What the menu of a run depends on, and what following it starts from. */
export type RunFacts = RunKey &
  Pick<Run, 'workflow' | 'workflow_path' | 'branch' | 'status' | 'conclusion' | 'number' | 'title'> &
  Pick<Run, 'created_at'> &
  Partial<Pick<RunSummary, 'jobs_done' | 'jobs_total'>>

export type PrFacts = Pick<PrSummary, 'repo' | 'number' | 'branch' | 'url'>

/** A test as a list or a page of results shows it; `line` is absent where the report has none. */
export type TestFacts = Pick<E2ETest, 'id' | 'framework' | 'spec' | 'project' | 'title_path' | 'quarantine'> &
  Partial<Pick<E2ETest, 'line'>>

/** What the app has already read about the thing of a menu; what is absent was not read yet. `follow` is null for a run nobody follows. */
export type Held = {
  origin?: Origin | undefined
  view?: RunView | undefined
  run?: RunFacts | undefined
  follow?: Follow | null | undefined
  job?: JobView | undefined
  step?: StepView | undefined
  pr?: PrFacts | undefined
  test?: TestFacts | undefined
}

const VIEWS: ReadonlySet<string> = new Set(['run'])
const RUNS: ReadonlySet<string> = new Set(['runs', 'runsPage', 'fleet', 'overview', 'pr', 'prRuns'])
const FOLLOWS: ReadonlySet<string> = new Set(['follows'])
const PRS: ReadonlySet<string> = new Set(['prs', 'openPrs', 'prsPage', 'pr'])
const TESTS: ReadonlySet<string> = new Set([
  'e2eTest',
  'e2eHistory',
  'e2eRunTests',
  'e2eReport',
  'e2eTests',
  'e2eErrorTests',
])

type Answer = { asked: Fields; data: unknown }

const answers = (queries: Queries, of: ReadonlySet<string>): Answer[] =>
  Object.values(queries).flatMap((q) =>
    q?.endpointName !== undefined && q.data !== undefined && of.has(q.endpointName)
      ? [{ asked: isRecord(q.originalArgs) ? q.originalArgs : {}, data: q.data }]
      : [],
  )

type Choose<T> = (o: Fields) => T | null | undefined

const search = <T>(value: unknown, choose: Choose<T>): T | undefined => {
  if (!isRecord(value)) return undefined
  const hit = Array.isArray(value) ? undefined : choose(value)
  if (hit !== undefined) return hit ?? undefined
  for (const inner of Object.values(value)) {
    const found = search(inner, choose)
    if (found !== undefined) return found
  }
  return undefined
}

const first = <T>(all: readonly Answer[], choose: Choose<T>): T | undefined => {
  for (const { data } of all) {
    const found = search(data, choose)
    if (found !== undefined) return found
  }
  return undefined
}

const sameRun = (a: RunKey, b: RunKey): boolean =>
  a.id === b.id && a.repo === b.repo && (a.attempt === b.attempt || a.attempt === 0 || b.attempt === 0)

const isRunLike = (o: Fields): boolean => typeof o['created_at'] === 'string' && 'workflow' in o

const listedRun = (queries: Queries, is: (r: RunKey) => boolean): (RunFacts & Origin) | undefined =>
  first(answers(queries, RUNS), (o) => (isRunLike(o) ? (isRunSummary(o) && is(o) ? o : null) : undefined))

const viewOf = (queries: Queries, run: RunKey): RunView | undefined => {
  const all = answers(queries, VIEWS)
    .flatMap(({ asked, data }) =>
      isRunView(data) && sameRun(data.run, run) ? [{ attempt: asked['attempt'], view: data }] : [],
    )
    .toSorted((a, b) => b.view.run.attempt - a.view.run.attempt)
  return (all.find((a) => a.attempt === run.attempt) ?? all[0])?.view
}

const isFollowLike = (o: Fields): o is Follow =>
  typeof o['id'] === 'number' && typeof o['jobsTotal'] === 'number' && Array.isArray(o['sinks'])

const followOfRun = (queries: Queries, run: RunKey): Follow | null | undefined => {
  const all = answers(queries, FOLLOWS)
  if (all.length === 0) return undefined
  const one = first(all, (o) =>
    isFollowLike(o) ? (o.id === run.id && o.repo === run.repo ? o : null) : undefined,
  )
  return one ?? null
}

const isPrLike = (o: Fields): o is PrFacts =>
  typeof o['number'] === 'number' && typeof o['branch'] === 'string' && typeof o['head_sha'] === 'string'

const isTestLike = (o: Fields): o is TestFacts =>
  typeof o['spec'] === 'string' && typeof o['framework'] === 'string' && Array.isArray(o['title_path'])

const isOf = (o: Fields, repo: string): boolean => o['repo'] === undefined || o['repo'] === repo

const isOver = (r: RunFacts): number => Number(r.status === 'completed')

/** The newest attempt, as told by the answer that saw it end when one of them did. */
const newest = (all: readonly (RunFacts | undefined)[]): RunFacts | undefined =>
  all.filter((r) => r !== undefined).toSorted((a, b) => b.attempt - a.attempt || isOver(b) - isOver(a))[0]

const heldRun = (queries: Queries, asked: RunKey): Held => {
  const follow = followOfRun(queries, asked)
  const told = follow && sameRun(follow, asked) ? { ...follow, created_at: follow.startedAt } : undefined
  const view = viewOf(queries, asked)
  const listed = listedRun(queries, (r) => sameRun(r, asked))
  const run = newest([view?.run, told, listed])
  if (!run) return { follow }
  return {
    follow,
    run,
    view: view?.run.attempt === run.attempt ? view : undefined,
    origin: view?.run ?? listed ?? listedRun(queries, (r) => r.repo === asked.repo),
  }
}

const heldPart = (queries: Queries, { run, job: id, ...part }: Part): Held => {
  const view = viewOf(queries, run)
  const job = view?.jobs?.find((j) => j.id === id)
  const around = view?.run ?? listedRun(queries, (r) => sameRun(r, run))
  return {
    view,
    run: around,
    job,
    step: 'step' in part ? job?.step_views?.find((s) => s.number === part.step) : undefined,
    origin: around ?? listedRun(queries, (r) => r.repo === run.repo),
  }
}

/** The page of a run on screen when the thing is a part of that very run, so that it can open there. */
export const screenOf = (queries: Queries, here: string, thing: Thing): RunRoute | null => {
  const at = parseRoute(here)
  if (at.name !== 'run' || !('job' in thing)) return null
  const attempt = at.attempt || (viewOf(queries, at)?.run.attempt ?? 0)
  return sameRun({ ...at, attempt }, thing.run) ? at : null
}

const ACTIONS: ReadonlySet<string> = new Set(['githubActions'])

/** The answer of a server that has the GitHub actions switched off: it holds for every repository, so one is enough. */
export const actionsOff = (queries: Queries): Capabilities | undefined =>
  answers(queries, ACTIONS)
    .map((a) => readCapabilities(a.data))
    .find((caps) => !caps.enabled)

/** Reads the cache for a thing, so that its menu is whole in the first frame and asks for nothing that is on screen. */
export const heldFor = (queries: Queries, thing: Thing): Held => {
  switch (thing.kind) {
    case 'run':
      return heldRun(queries, thing.run)
    case 'job':
    case 'step':
    case 'line':
      return heldPart(queries, thing)
    case 'pr':
      return {
        pr: first(answers(queries, PRS), (o) =>
          isPrLike(o) ? (o.number === thing.number && o.repo === thing.repo ? o : null) : undefined,
        ),
      }
    case 'test':
      return {
        test: first(
          answers(queries, TESTS).filter((a) => !a.asked['repo'] || a.asked['repo'] === thing.repo),
          (o) => (isTestLike(o) ? (o.id === thing.test && isOf(o, thing.repo) ? o : null) : undefined),
        ),
      }
    case 'workflow':
    case 'repo':
      return { origin: listedRun(queries, (r) => r.repo === repoOfThing(thing)) }
    default:
      return {}
  }
}
