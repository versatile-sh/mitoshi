import { api } from '../../api/api'
import { refreshRawConfig } from './api'
import { readOrgsDoc, type OrgsDoc, type OrgsPut } from './orgsModel'

const orgsApi = api.injectEndpoints({
  endpoints: (b) => ({
    orgs: b.query<OrgsDoc | null, void>({
      query: () => ({ path: 'settings/orgs' }),
      transformResponse: readOrgsDoc,
    }),
    saveOrgs: b.mutation<OrgsDoc | null, OrgsPut>({
      query: (put) => ({ path: 'settings/orgs', method: 'PUT', body: put }),
      transformResponse: readOrgsDoc,
      onQueryStarted: async (put, { dispatch, queryFulfilled }) => {
        const optimistic = dispatch(
          orgsApi.util.updateQueryData('orgs', undefined, (doc) => {
            if (doc) Object.assign(doc, { selected: put.owners, chosen: true })
          }),
        )
        try {
          const { data } = await queryFulfilled
          void dispatch(orgsApi.util.upsertQueryData('orgs', undefined, data))
          void dispatch(api.util.invalidateTags(['Live']))
          refreshRawConfig(dispatch)
        } catch {
          optimistic.undo()
        }
      },
    }),
  }),
})

export const { useOrgsQuery, useSaveOrgsMutation } = orgsApi
