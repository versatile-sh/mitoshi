import { api } from '../../api/api'
import type { AlertingView } from './types'

const alertingApi = api.injectEndpoints({
  endpoints: (b) => ({
    alerting: b.query<AlertingView, void>({ query: () => ({ path: 'alerting' }) }),
  }),
})

export const { useAlertingQuery } = alertingApi
