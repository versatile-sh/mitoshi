import { api } from '../../api/api'
import { readCostDoc, type CostDoc, type CostPut } from './costModel'

const costPricesApi = api.injectEndpoints({
  endpoints: (b) => ({
    costPrices: b.query<CostDoc | null, void>({
      query: () => ({ path: 'settings/cost' }),
      transformResponse: readCostDoc,
    }),
    saveCostPrices: b.mutation<CostDoc | null, CostPut>({
      query: (put) => ({ path: 'settings/cost', method: 'PUT', body: put }),
      transformResponse: readCostDoc,
      onQueryStarted: async (_put, { dispatch, queryFulfilled }) => {
        try {
          const { data } = await queryFulfilled
          void dispatch(costPricesApi.util.upsertQueryData('costPrices', undefined, data))
        } catch {
          return
        }
      },
    }),
  }),
})

export const { useCostPricesQuery, useSaveCostPricesMutation } = costPricesApi
