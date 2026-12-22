import { api, currentTransport } from '../../api/api'
import type { AlertDraft, AlertingView, Delivery, DraftEffect, Effect, RecentAlerts } from './types'

const alertingApi = api.injectEndpoints({
  endpoints: (b) => ({
    alerting: b.query<AlertingView, void>({ query: () => ({ path: 'alerting' }) }),
    recentAlerts: b.query<RecentAlerts, void>({ query: () => ({ path: 'alerting/recent' }) }),
    alertEffect: b.query<Effect, void>({ query: () => ({ path: 'alerting/effect' }) }),
    draftEffect: b.query<DraftEffect, AlertDraft>({
      query: (body) =>
        currentTransport().mode === 'demo'
          ? { path: 'alerting/draft' }
          : { path: 'alerting/effect', method: 'POST', body },
      keepUnusedDataFor: 30,
    }),
    testSink: b.mutation<Delivery, string>({
      query: (name) => ({
        path: `settings/sinks/${encodeURIComponent(name)}/test`,
        method: 'POST',
        body: {},
      }),
    }),
  }),
})

/** Reads the rules, the sinks and what they did again after a change of the settings. */
export const refreshAlerting = (
  dispatch: (
    action: ReturnType<
      typeof alertingApi.endpoints.alerting.initiate | typeof alertingApi.endpoints.alertEffect.initiate
    >,
  ) => unknown,
): void => {
  void dispatch(alertingApi.endpoints.alerting.initiate(undefined, { forceRefetch: true, subscribe: false }))
  void dispatch(
    alertingApi.endpoints.alertEffect.initiate(undefined, { forceRefetch: true, subscribe: false }),
  )
}

export const {
  useAlertingQuery,
  useRecentAlertsQuery,
  useAlertEffectQuery,
  useDraftEffectQuery,
  useTestSinkMutation,
} = alertingApi
