import { api, type RunKey } from '../../api/api'
import type { AppDispatch, RootState } from '../../app/store'
import { diagnosisApi } from '../diagnosis/api'
import { e2eApi } from '../e2e/e2eApi'
import { jobLogApi } from '../joblog/api'
import type { Reads } from './copies'

const once = { subscribe: false } as const

const hasEnded = (run: RunKey, job: number) => (_: AppDispatch, state: () => RootState) =>
  api.endpoints.run.select(run)(state()).data?.jobs?.find((j) => j.id === job)?.status === 'completed'

/** The reads of the copy items, each made only when somebody asks for it and answered from the cache when the page has it. */
export const readsOf = (dispatch: AppDispatch): Reads => ({
  view: (run) => dispatch(api.endpoints.run.initiate(run, once)).unwrap(),
  causes: (run) => dispatch(e2eApi.endpoints.e2eCauses.initiate(run, once)).unwrap(),
  failures: async (run) =>
    (await dispatch(diagnosisApi.endpoints.diagnosis.initiate(run, once)).unwrap()).failures ?? [],
  log: async (run, job) => {
    const done = dispatch(hasEnded(run, job))
    return (await dispatch(jobLogApi.endpoints.jobLog.initiate({ ...run, job, done }, once)).unwrap()).text
  },
  test: async ({ repo, test, run }) =>
    run
      ? (await dispatch(e2eApi.endpoints.e2eTest.initiate({ ...run, test }, once)).unwrap()).test
      : (await dispatch(e2eApi.endpoints.e2eHistory.initiate({ repo, test }, once)).unwrap()).test,
})
