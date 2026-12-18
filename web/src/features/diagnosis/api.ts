import { api, type RunKey } from '../../api/api'
import type { Diagnosis } from './types'

export const diagnosisApi = api.injectEndpoints({
  endpoints: (b) => ({
    diagnosis: b.query<Diagnosis, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/diagnosis', params: { repo, id, attempt } }),
    }),
  }),
})

export const { useDiagnosisQuery } = diagnosisApi
