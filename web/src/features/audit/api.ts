import { api, currentTransport } from '../../api/api'
import { filterParams, type AuditFilters } from './filters'
import { readAuditPage, readChain, type AuditPageData, type ChainReport } from './derive'

type PageArg = { filters: AuditFilters; cursor: string }

const auditApi = api.injectEndpoints({
  endpoints: (b) => ({
    auditPage: b.query<AuditPageData, PageArg>({
      query: ({ filters, cursor }) => ({
        path: 'admin/audit',
        params: { ...filterParams(filters), cursor, limit: 100 },
      }),
      transformResponse: (body: unknown) => readAuditPage(body),
    }),
    auditChain: b.query<ChainReport | null, void>({
      query: () => ({ path: 'admin/audit/verify' }),
      transformResponse: (body: unknown) => readChain(body),
    }),
  }),
})

export const { useAuditPageQuery, useAuditChainQuery } = auditApi

/** URL of the CSV or NDJSON export for the filters currently applied. */
export const exportUrl = (filters: AuditFilters, format: 'csv' | 'ndjson'): string =>
  currentTransport().url({ path: 'admin/audit/export', params: { ...filterParams(filters), format } })
