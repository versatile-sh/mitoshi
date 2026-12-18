import { api } from '../../api/api'
import { readCompliance, type Compliance } from './read'

const complianceApi = api.injectEndpoints({
  endpoints: (b) => ({
    compliance: b.query<Compliance | null, void>({
      query: () => ({ path: 'admin/compliance' }),
      transformResponse: (body: unknown) => readCompliance(body),
    }),
  }),
})

export const { useComplianceQuery } = complianceApi
