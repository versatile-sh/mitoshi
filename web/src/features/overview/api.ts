import { api, currentTransport } from '../../api/api'
import { readPanels } from './panelConfig'
import type { Overview, PanelSpec } from './types'

const overviewApi = api.injectEndpoints({
  endpoints: (b) => ({
    overview: b.query<Overview, void>({
      query: () => ({ path: 'overview' }),
    }),
    panels: b.query<PanelSpec[], void>({
      query: () => ({ path: 'config' }),
      transformResponse: (body: unknown) => readPanels(body),
    }),
  }),
})

export const { useOverviewQuery, usePanelsQuery } = overviewApi

const POLL_MS = 15_000

export const useOverview = () =>
  useOverviewQuery(undefined, { pollingInterval: currentTransport().mode === 'demo' ? 0 : POLL_MS })
