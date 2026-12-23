import { api, currentTransport } from '../../api/api'
import { withAsking } from '../../api/quiet'
import { untilRead } from '../performance/reads'
import { usePending, useWindowArg, type WindowArg } from '../performance/useWindow'
import { readTuning, stillReading, type TuningReport } from './report'
import { readRunners, type RunnerReport } from './runners'
import { readStorage, type StorageReport } from './storage'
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

const noStorageYet = (s: StorageReport): boolean =>
  s.pending > 0 && s.usage.length === 0 && s.caches === null && s.artifacts === null

const noModelYet = (w: WhatIf): boolean => stillReading(w) > 0 && w.today === null

/** Where the runner time of the range went, what bought nothing and the changes worth making. */
export const useTuning = (repo?: string) => {
  const arg = useWindowArg(repo)
  const { options, report } = usePending()
  const result = useTuningQuery(arg, options)
  const d = result.data
  report((d?.reads.pending ?? 0) + (d?.coverage.pending ?? 0) + (d?.pullReads.pending ?? 0))
  return { ...untilRead(result, noTimeYet), arg }
}

export type TuningRead = ReturnType<typeof useTuning>

/** The processor and the memory of the jobs of the range, with the runner that fits each. */
export const useRunnerSizes = (repo?: string) => {
  const arg = useWindowArg(repo)
  const { options, report } = usePending()
  const result = useRunnerSizesQuery(arg, options)
  const d = result.data
  report((d?.reads.pending ?? 0) + (d?.coverage.pending ?? 0))
  return { ...untilRead(result, noJobsYet), arg }
}

/** What every repository keeps in caches or, for one, its caches and its artifacts. */
export const useStorage = (repo?: string) => {
  const arg = useWindowArg(repo)
  const { options, report } = usePending()
  const result = useStorageQuery(arg, options)
  report(result.data?.pending ?? 0)
  return { ...untilRead(result, noStorageYet), arg }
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

/** The model of one workflow and its answer to the changes; the last answer stays while the next one is on its way. */
export const useWhatIf = (repo: string, workflow: string, edits: string[]) => {
  const window = useWindowArg(repo, workflow)
  const { options, report } = usePending()
  const result = useWhatIfQuery({ window, edits }, { ...options, selectFromResult: withAsking })
  const d = result.data
  report((d?.reads.pending ?? 0) + (d?.coverage.pending ?? 0))
  return untilRead(result, noModelYet)
}
