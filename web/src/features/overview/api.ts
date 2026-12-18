import { api } from '../../api/api'
import { timeQuery, useTimeRange, type TimeQuery } from '../../app/range'
import { readPanels } from './panelConfig'
import type { Overview, PanelSpec } from './types'

const overviewApi = api.injectEndpoints({
  endpoints: (b) => ({
    overview: b.query<Overview, TimeQuery>({
      query: ({ since, until }) => ({ path: 'overview', params: { since, until } }),
      providesTags: ['Live'],
    }),
    panels: b.query<PanelSpec[], void>({
      query: () => ({ path: 'config' }),
      transformResponse: (body: unknown) => readPanels(body),
    }),
  }),
})

export const { useOverviewQuery, usePanelsQuery } = overviewApi

export const useOverview = () => useOverviewQuery(timeQuery(useTimeRange()))
