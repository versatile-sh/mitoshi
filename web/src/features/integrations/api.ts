import { api } from '../../api/api'
import { readIntegrations, type IntegrationsDoc } from './read'

const integrationsApi = api.injectEndpoints({
  endpoints: (b) => ({
    integrations: b.query<IntegrationsDoc | null, void>({
      query: () => ({ path: 'integrations' }),
      transformResponse: (body: unknown) => readIntegrations(body),
    }),
  }),
})

export const { useIntegrationsQuery } = integrationsApi
