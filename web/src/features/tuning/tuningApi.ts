import { api, currentTransport } from '../../api/api'
import { withAsking } from '../../api/quiet'
import { untilRead } from '../performance/reads'
import { usePending, useWindowArg, type WindowArg } from '../performance/useWindow'
import { inScope, nodesIn, readTuning, stillReading, type TuningReport } from './report'
import { readRunners, type RunnerReport } from './runners'
import { isWithoutStorage, lateStorage, readStorage, type StorageReport } from './storage'
import { readWhatIf, type WhatIf } from './whatif'

const tuningApi = api.injectEndpoints({
  endpoints: (b) => ({
    tuning: b.query<TuningReport, WindowArg>({
      query: (params) => ({ path: 'tuning', params }),
      transformResponse: readTuning,
      providesTags: ['Live'],
    }),
    whatIf: b.query<WhatIf, { window: WindowArg; edits: string[] }>({
      query: ({ window, edits }) => ({ path: 'tuning/whatif', params: { ...window, edit: edits } }),
      transformResponse: readWhatIf,
      providesTags: ['Live'],
    }),
    runnerSizes: b.query<RunnerReport, WindowArg>({
      query: (params) => ({ path: 'tuning/runners', params }),
      transformResponse: readRunners,
      providesTags: ['Live'],
    }),
    storage: b.query<StorageReport, WindowArg>({
      query: (params) => ({ path: 'tuning/storage', params }),
      transformResponse: readStorage,
      providesTags: ['Live'],
    }),
  }),
})

const { useTuningQuery, useWhatIfQuery, useRunnerSizesQuery, useStorageQuery } = tuningApi

const noTimeYet = (t: TuningReport): boolean => stillReading(t) > 0 && t.map.workflows.length === 0

const noJobsYet = (r: RunnerReport): boolean => stillReading(r) > 0 && r.jobs.length === 0

const noStorageYet = (s: StorageReport): boolean => s.pending > 0 && isWithoutStorage(s)

const noModelYet = (w: WhatIf): boolean => stillReading(w) > 0 && w.today === null

/** Where the machine time of the range went, what bought nothing and the changes worth making. The answer from before the filters changed stays until the next one is there, if it says something of what they hold now. */
export const useTuning = (repo?: string, workflow?: string) => {
  const arg = useWindowArg(repo, workflow)
  const { options, report } = usePending()
  const result = useTuningQuery(arg, options)
  const d = result.data
  report(
    (d?.reads.pending ?? 0) + (d?.coverage.pending ?? 0) + (d?.pullReads.pending ?? 0),
    d?.reads,
    d?.pullReads,
  )
  const left = result.currentData === undefined
  const isBlank = (t: TuningReport): boolean =>
    noTimeYet(t) || (left && nodesIn(t.map.workflows, { repo, workflow }).length === 0)
  return { ...untilRead(result, isBlank, (t) => (t.map.workflows.length === 0 ? t.reads : null)), arg }
}

/** What the panels take of the answer about the machine time. */
export type TuningRead = Pick<ReturnType<typeof useTuning>, 'data' | 'isLoading' | 'arg'>

/** The processor and the memory of the jobs of the range, with the runner that fits each. The answer from before stays as it does for the machine time. */
export const useRunnerSizes = (repo?: string, workflow?: string) => {
  const arg = useWindowArg(repo, workflow)
  const { options, report } = usePending()
  const result = useRunnerSizesQuery(arg, options)
  const d = result.data
  report((d?.reads.pending ?? 0) + (d?.coverage.pending ?? 0), d?.reads)
  const left = result.currentData === undefined
  const isBlank = (r: RunnerReport): boolean =>
    noJobsYet(r) || (left && !r.jobs.some(inScope({ repo, workflow })))
  return { ...untilRead(result, isBlank, (r) => (r.jobs.length === 0 ? r.reads : null)), arg }
}

/** What every repository keeps in caches or, for one, its caches and its artifacts. */
export const useStorage = (repo?: string) => {
  const arg = useWindowArg(repo)
  const { options, report } = usePending()
  const result = useStorageQuery(arg, options)
  report(result.data?.pending ?? 0, result.data?.usageReads)
  return { ...untilRead(result, noStorageYet, lateStorage), arg }
}

/** URL of the CSV of the suggestions, or of the losses. */
export const tuningCsv = (arg: WindowArg, table?: 'losses'): string =>
  currentTransport().url({ path: 'tuning', params: { ...arg, table, format: 'csv' } })

/** URL of the CSV of the runner sizes. */
export const runnersCsv = (arg: WindowArg): string =>
  currentTransport().url({ path: 'tuning/runners', params: { ...arg, format: 'csv' } })

/** URL of the CSV of the caches, or of the artifacts, of one repository; without one, of the use of each. */
export const storageCsv = (arg: WindowArg, table?: 'artifacts'): string =>
  currentTransport().url({ path: 'tuning/storage', params: { ...arg, table, format: 'csv' } })

/** The model of one workflow and its answer to the changes; the last answer stays while the next one is on its way, and beside the refusal of a change. */
export const useWhatIf = (repo: string, workflow: string, edits: string[]) => {
  const window = useWindowArg(repo, workflow)
  const { options, report } = usePending()
  const { last: data, ...rest } = useWhatIfQuery(
    { window, edits },
    { ...options, selectFromResult: (r) => ({ ...withAsking(r), last: r.data }) },
  )
  report((data?.reads.pending ?? 0) + (data?.coverage.pending ?? 0), data?.reads)
  return untilRead({ ...rest, data }, noModelYet, (w) => (w.today === null ? w.reads : null))
}
