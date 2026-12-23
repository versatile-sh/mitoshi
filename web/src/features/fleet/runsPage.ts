import { matchesRepo, matchesRun, type Variables } from '../../app/variables'
import { asRecord, num, texts } from '../../model/read'
import { isRunSummaries } from '../../model/guards'
import type { RunSummary } from '../../model/types'
import { underWorkflow } from '../../lib/workflow'
import { activeFirst, countsOf, matchesSearch, matchesStatus, type StatusFilter } from '../runs/filter'
import { facets, newestFirst } from './derive'
import type { Facets } from './types'

/** The beginning of the list of runs over many repositories, and how many runs there are: `in_range` in the time range and the filters, `found` of them by the search, and `total` of these with the status, which `runs` begins.
 * `cut` repositories ran more in the range than the server holds of one, `kept` runs, so that their older ones are missing. */
export type RunsPage = {
  runs: RunSummary[]
  total: number
  found: number
  in_range: number
  running: number
  failed: number
  passed: number
  repos: number
  cut: number
  kept: number
  newest: string | null
}

/** The most runs a list over many repositories is asked for, as the server allows. */
export const MOST_RUNS = 1000

const STEPS = [100, 300, MOST_RUNS] as const

const FEW_REPOS = 10

/** How many runs a list is asked for when its reader comes to the end of the `here` that are there. */
export const nextStep = (here: number): number => STEPS.find((most) => most > here) ?? MOST_RUNS

/** How many runs a list over so many repositories begins with: those of a few are mostly all there, so that a search or a status needs no other answer. */
export const firstStep = (repos: number): number => nextStep(repos > FEW_REPOS ? 0 : STEPS[0])

/** Reads the answer of `GET /api/fleet/runs`. */
export const readRunsPage = (body: unknown): RunsPage => {
  const v = asRecord(body)
  if (!isRunSummaries(v['runs'])) throw new Error('Unexpected runs payload from the server')
  return {
    runs: v['runs'].map(underWorkflow),
    total: num(v['total']),
    found: num(v['found']),
    in_range: num(v['in_range']),
    running: num(v['running']),
    failed: num(v['failed']),
    passed: num(v['passed']),
    repos: num(v['repos']),
    cut: num(v['cut']),
    kept: num(v['kept']),
    newest: typeof v['newest'] === 'string' ? v['newest'] : null,
  }
}

/** Whether every run of the range is there, so that a search or a status needs no other answer. */
export const isWhole = (page: RunsPage): boolean => page.runs.length >= page.in_range

/** A page that is whole, narrowed to a status and a search as the server would do it. */
export const narrowed = (page: RunsPage, status: StatusFilter, search: string): RunsPage => {
  const found = page.runs.filter((r) => matchesSearch(r, search))
  const runs = found.filter((r) => matchesStatus(r, status))
  return { ...page, runs, total: runs.length, found: found.length, ...countsOf(found) }
}

/** What a list of runs over many repositories is about, and how much of it is asked for. */
export type RunsQuestion = { vars: Variables; status: StatusFilter; search: string; limit: number }

/** The page the server would make of the runs of `repos`, for the sample data, which has no server. */
export const runsPageOf = (
  held: readonly RunSummary[],
  repos: readonly string[],
  { vars, status, search, limit }: RunsQuestion,
): RunsPage => {
  const picked = newestFirst(held.filter((r) => matchesRepo(r.repo, vars)))
  const runs = activeFirst(picked.filter((r) => matchesRun(r, vars)))
  const page = narrowed(
    {
      runs,
      total: 0,
      found: 0,
      in_range: runs.length,
      running: 0,
      failed: 0,
      passed: 0,
      repos: repos.filter((r) => matchesRepo(r, vars)).length,
      cut: 0,
      kept: 0,
      newest: picked[0]?.created_at ?? null,
    },
    status,
    search,
  )
  return { ...page, runs: page.runs.slice(0, limit) }
}

/** What the filters over many repositories can be set to, and how many values each has when these are only the ones most runs have. */
export type RunsFilters = { options: Facets; total: Record<keyof Facets, number> }

const KEYS = ['workflow', 'branch', 'event', 'actor'] as const

const eachKey = <T>(of: (key: keyof Facets) => T): Record<keyof Facets, T> => ({
  workflow: of('workflow'),
  branch: of('branch'),
  event: of('event'),
  actor: of('actor'),
})

/** Reads the answer of `GET /api/fleet/options`. */
export const readRunsFilters = (body: unknown): RunsFilters => {
  const v = asRecord(body)
  return {
    options: eachKey((key) => texts(asRecord(v[key])['options']).toSorted((a, b) => a.localeCompare(b))),
    total: eachKey((key) => num(asRecord(v[key])['total'])),
  }
}

/** The filters the server would offer for the runs of the `picked` repositories, or of all while none is, for the sample data. */
export const runsFiltersOf = (held: readonly RunSummary[], picked: readonly string[] = []): RunsFilters => {
  const options = facets(picked.length > 0 ? held.filter((r) => picked.includes(r.repo)) : held)
  return { options, total: eachKey((key) => options[key].length) }
}

/** Whether every value of every filter is there, so that typing needs no other answer. */
export const areWhole = ({ options, total }: RunsFilters): boolean =>
  KEYS.every((key) => options[key].length >= total[key])
