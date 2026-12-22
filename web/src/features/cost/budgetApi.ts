import { api } from '../../api/api'
import { readBudgetDoc, type BudgetDoc, type BudgetPut } from './budget'

const budgetApi = api.injectEndpoints({
  endpoints: (b) => ({
    budget: b.query<BudgetDoc, void>({
      query: () => ({ path: 'settings/cost' }),
      transformResponse: readBudgetDoc,
    }),
    saveBudget: b.mutation<BudgetDoc, BudgetPut>({
      query: (put) => ({ path: 'settings/cost', method: 'PUT', body: put }),
      transformResponse: readBudgetDoc,
      invalidatesTags: ['Live'],
    }),
  }),
})

export const { useBudgetQuery, useSaveBudgetMutation } = budgetApi
