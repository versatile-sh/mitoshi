import { api, poll } from '../../api/api'

/** What GitHub still accepts this hour from the credential Mitoshi uses, and the share of it Mitoshi may spend on its own. */
export type RequestBudget = {
  limit: number
  remaining: number
  resetAt: string
  share: { percent: number; limit: number; spent: number }
}

/** Stands for the budget of a GitHub that counts no requests, as an Enterprise Server does unless its administrator sets a limit. */
export const NO_LIMIT = 'no limit'

export type Requests = RequestBudget | typeof NO_LIMIT

export type BudgetLevel = 'fine' | 'low' | 'out'

const LOW = 0.2
const BUDGET_POLL_MS = 30_000

const record = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null ? { ...v } : {})
const count = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : 0)

/** Reads the body of `GET /api/github/budget`; null while nothing is known of a limit. */
export const readRequestBudget = (body: unknown): Requests | null => {
  if (record(body).no_limit === true) return NO_LIMIT
  const rate = record(record(body).rate)
  const share = record(record(body).share)
  const limit = count(rate.limit)
  if (limit === 0 || typeof rate.reset !== 'string') return null
  return {
    limit,
    remaining: Math.min(count(rate.remaining), limit),
    resetAt: rate.reset,
    share: { percent: count(share.percent), limit: count(share.limit), spent: count(share.spent) },
  }
}

export const budgetLevel = (b: RequestBudget): BudgetLevel =>
  b.remaining === 0 ? 'out' : b.remaining / b.limit < LOW ? 'low' : 'fine'

/** The requests of this hour that other programs sent with the same credential. */
export const spentElsewhere = (b: RequestBudget): number => Math.max(0, b.limit - b.remaining - b.share.spent)

const budgetApi = api.injectEndpoints({
  endpoints: (b) => ({
    requestBudget: b.query<Requests | null, void>({
      query: () => ({ path: 'github/budget' }),
      providesTags: ['Live'],
      transformResponse: (body: unknown) => readRequestBudget(body),
    }),
  }),
})

/** The request budget, read again while the page is looked at; asking costs no request of the limit. */
export const useRequestBudget = (skip: boolean) =>
  budgetApi.useRequestBudgetQuery(undefined, { skip, ...poll(BUDGET_POLL_MS) })
