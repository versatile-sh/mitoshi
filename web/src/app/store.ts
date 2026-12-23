import {
  configureStore,
  createListenerMiddleware,
  isAnyOf,
  type ThunkDispatch,
  type UnknownAction,
} from '@reduxjs/toolkit'
import { api } from '../api/api'
import { settleEarly } from '../api/early'
import { writeStored } from './persist'
import { STORAGE, setThemePreference, toggleSidebar, toggleTheme, uiSlice } from './uiSlice'
import { syncWorkspace, type SyncRoot } from './workspaceSync'
import { savesPreferences, workspaceSlice } from './workspaceSlice'

const listener = createListenerMiddleware()
const listen = listener.startListening.withTypes<SyncRoot, ThunkDispatch<SyncRoot, unknown, UnknownAction>>()

listen({
  matcher: isAnyOf(toggleTheme, setThemePreference),
  effect: (_, l) => {
    const { theme, themePreference } = l.getState().ui
    document.documentElement.dataset.theme = theme
    writeStored(STORAGE.theme, themePreference === 'system' ? null : themePreference)
  },
})

listen({
  actionCreator: toggleSidebar,
  effect: (_, l) => {
    writeStored(STORAGE.sidebar, l.getState().ui.sidebarCollapsed ? 'collapsed' : null)
  },
})

listen({ matcher: isAnyOf(...savesPreferences), effect: syncWorkspace })

export const createStore = () =>
  configureStore({
    reducer: { [api.reducerPath]: api.reducer, ui: uiSlice.reducer, workspace: workspaceSlice.reducer },
    middleware: (m) => m().prepend(listener.middleware).concat(settleEarly, api.middleware),
  })

export type AppStore = ReturnType<typeof createStore>
export type RootState = ReturnType<AppStore['getState']>
export type AppDispatch = AppStore['dispatch']
