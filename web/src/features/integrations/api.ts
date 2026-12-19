import { api } from '../../api/api'
import { readIntegrations, type IntegrationsDoc } from './read'
import { readHookResult, readWebhooks, type HookResult, type WebhooksDoc } from './webhooks'

export type HookRequest = { scope: string; callback_url?: string; ping?: boolean }

const integrationsApi = api.injectEndpoints({
  endpoints: (b) => ({
    integrations: b.query<IntegrationsDoc | null, void>({
      query: () => ({ path: 'integrations' }),
      transformResponse: (body: unknown) => readIntegrations(body),
    }),
    webhooks: b.query<WebhooksDoc | null, void>({
      query: () => ({ path: 'integrations/webhooks' }),
      transformResponse: (body: unknown) => readWebhooks(body),
    }),
    setupWebhook: b.mutation<HookResult | null, HookRequest>({
      query: (body) => ({ path: 'integrations/webhooks/setup', method: 'POST', body }),
      transformResponse: (body: unknown) => readHookResult(body),
    }),
    verifyWebhook: b.mutation<HookResult | null, HookRequest>({
      query: (body) => ({ path: 'integrations/webhooks/verify', method: 'POST', body }),
      transformResponse: (body: unknown) => readHookResult(body),
    }),
  }),
})

export const { useIntegrationsQuery, useWebhooksQuery, useSetupWebhookMutation, useVerifyWebhookMutation } =
  integrationsApi
