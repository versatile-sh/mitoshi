import { api } from '../../api/api'
import { readAiDoc, type AiDoc, type AiPut } from './aiModel'

export type AiArg = { tenant: string }

const aiApi = api.injectEndpoints({
  endpoints: (b) => ({
    adminAi: b.query<AiDoc | null, AiArg>({
      query: ({ tenant }) => ({ path: 'admin/ai', params: tenant === '' ? {} : { tenant } }),
      transformResponse: readAiDoc,
    }),
    saveAdminAi: b.mutation<AiDoc | null, AiArg & { put: AiPut }>({
      query: ({ tenant, put }) => ({
        path: 'admin/ai',
        params: tenant === '' ? {} : { tenant },
        method: 'PUT',
        body: put,
      }),
      transformResponse: readAiDoc,
      onQueryStarted: async ({ tenant }, { dispatch, queryFulfilled }) => {
        try {
          const { data } = await queryFulfilled
          void dispatch(aiApi.util.upsertQueryData('adminAi', { tenant }, data))
        } catch {
          return
        }
      },
    }),
  }),
})

export const { useAdminAiQuery, useSaveAdminAiMutation } = aiApi
