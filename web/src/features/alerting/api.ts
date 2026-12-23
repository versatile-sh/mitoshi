import { api, currentTransport } from '../../api/api'
import type { AppDispatch } from '../../app/store'
import { asRecord, list, str } from '../../model/read'
import { readThreshold } from '../settings/model'
import type { AlertDraft, AlertingView, Delivery, DraftEffect, Effect, RecentAlerts } from './types'

/** Reads the rules and the sinks, with the thresholds of the detectors as the settings have them. */
export const readAlerting = (view: AlertingView): AlertingView => ({
  ...view,
  detectors: view.detectors.map((d) => ({
    ...d,
    describes: asRecord(d)['describes'] === true,
    fixed: str(asRecord(d)['fixed']),
    thresholds: list(asRecord(d)['thresholds']).map(readThreshold),
  })),
})

const alertingApi = api.injectEndpoints({
  endpoints: (b) => ({
    alerting: b.query<AlertingView, void>({
      query: () => ({ path: 'alerting' }),
      transformResponse: readAlerting,
    }),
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

const AGAIN = { forceRefetch: true, subscribe: false } as const

const refreshEffect = async (dispatch: AppDispatch): Promise<void> => {
  await dispatch(alertingApi.util.getRunningQueryThunk('alertEffect', undefined))
  await dispatch(alertingApi.endpoints.alertEffect.initiate(undefined, AGAIN))
}

/** Reads the rules, the sinks and what they did again after a change of the settings, also when an answer from before it is still on its way; it is done once the page knows the new ones. */
export const refreshAlerting = async (dispatch: AppDispatch): Promise<void> => {
  void refreshEffect(dispatch)
  await dispatch(alertingApi.util.getRunningQueryThunk('alerting', undefined))
  await dispatch(alertingApi.endpoints.alerting.initiate(undefined, AGAIN))
}

export const {
  useAlertingQuery,
  useRecentAlertsQuery,
  useAlertEffectQuery,
  useDraftEffectQuery,
  useTestSinkMutation,
} = alertingApi
