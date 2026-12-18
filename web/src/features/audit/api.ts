import { api } from '../../api/api'
import { readAudit, type AuditEntry } from './derive'

const auditApi = api.injectEndpoints({
  endpoints: (b) => ({
    audit: b.query<AuditEntry[], void>({
      query: () => ({ path: 'admin/audit', params: { limit: 500 } }),
      transformResponse: (body: unknown) => readAudit(body),
      providesTags: ['Live'],
    }),
  }),
})

export const { useAuditQuery } = auditApi
