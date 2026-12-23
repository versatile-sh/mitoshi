import { api } from '../../api/api'
import type { ExtensionsDoc, PanelAnswer } from './types'

export type PanelAsk = { panel: string; repo?: string; id?: number; attempt?: number; org?: string }

const zone = (): number => -new Date().getTimezoneOffset()

/** The extensions of this server: what is installed, its switches, and the panels they draw. */
export const extensionsApi = api.injectEndpoints({
  endpoints: (b) => ({
    extensions: b.query<ExtensionsDoc, void>({ query: () => ({ path: 'extensions' }) }),
    reloadExtensions: b.mutation<ExtensionsDoc, void>({
      query: () => ({ path: 'extensions/reload', method: 'POST', body: {} }),
      onQueryStarted: async (_arg, { dispatch, queryFulfilled }) => {
        const done = await queryFulfilled.catch(() => null)
        if (done) void dispatch(extensionsApi.util.upsertQueryData('extensions', undefined, done.data))
      },
    }),
    switchExtension: b.mutation<ExtensionsDoc, { name: string; enabled: boolean }>({
      query: ({ name, enabled }) => ({
        path: `extensions/${encodeURIComponent(name)}`,
        method: 'PATCH',
        body: { enabled },
      }),
      onQueryStarted: async ({ name, enabled }, { dispatch, queryFulfilled }) => {
        const asked = dispatch(
          extensionsApi.util.updateQueryData('extensions', undefined, (doc) => {
            const x = doc.extensions.find((e) => e.name === name)
            if (x) x.state = enabled ? 'ok' : 'off'
          }),
        )
        const done = await queryFulfilled.catch(() => null)
        if (done) void dispatch(extensionsApi.util.upsertQueryData('extensions', undefined, done.data))
        else asked.undo()
      },
    }),
    extensionPanel: b.query<PanelAnswer, PanelAsk>({
      query: (ask) => ({ path: 'panel', params: { ...ask, zone_min: zone() } }),
    }),
  }),
})

export const {
  useExtensionsQuery,
  useReloadExtensionsMutation,
  useSwitchExtensionMutation,
  useExtensionPanelQuery,
} = extensionsApi
