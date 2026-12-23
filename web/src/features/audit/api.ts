import { api, currentTransport } from '../../api/api'
import { getPrefs } from '../../lib/prefs'
import { fits, readAuditPage, readChain, type AuditPageData, type ChainReport } from './derive'
import { askedParams, type AuditFilters } from './filters'

/** The most the server gives at once. Reading the log is an event too, so it is read in few and long pages. */
export const PAGE_EVENTS = 500

const auditApi = api.injectEndpoints({
  endpoints: (b) => ({
    auditPage: b.infiniteQuery<AuditPageData, AuditFilters, string>({
      infiniteQueryOptions: {
        initialPageParam: '',
        getNextPageParam: (last) => (last.more && last.next ? last.next : undefined),
      },
      query: ({ queryArg, pageParam }) => ({
        path: 'admin/audit',
        params: { ...askedParams(queryArg, getPrefs().timezone), cursor: pageParam, limit: PAGE_EVENTS },
      }),
      transformResponse: (body: unknown, _, { queryArg }) => {
        const page = readAuditPage(body)
        if (currentTransport().mode !== 'demo') return page
        const asked = askedParams(queryArg, getPrefs().timezone)
        return { ...page, entries: page.entries.filter((e) => fits(e, asked)) }
      },
    }),
    auditChain: b.query<ChainReport | null, void>({
      query: () => ({ path: 'admin/audit/verify' }),
      transformResponse: (body: unknown) => readChain(body),
    }),
  }),
})

export const { useAuditPageInfiniteQuery, useAuditChainQuery } = auditApi

/** URL of the CSV or NDJSON export for the filters currently applied. */
export const exportUrl = (filters: AuditFilters, format: 'csv' | 'ndjson'): string =>
  currentTransport().url({
    path: 'admin/audit/export',
    params: { ...askedParams(filters, getPrefs().timezone), format },
  })
