import { api, type RunKey } from '../../api/api'
import { readDiagnosis } from './read'
import type { Diagnosis } from './types'

export const diagnosisApi = api.injectEndpoints({
  endpoints: (b) => ({
    diagnosis: b.query<Diagnosis, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/diagnosis', params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readDiagnosis(body),
    }),
  }),
})

export const { useDiagnosisQuery, useLazyDiagnosisQuery } = diagnosisApi
