import {
  configureStore,
  createListenerMiddleware,
  isAnyOf,
  type ThunkDispatch,
  type UnknownAction,
} from '@reduxjs/toolkit'
import { api } from '../api/api'
import { writeStored } from './persist'
import { STORAGE, toggleSidebar, toggleTheme, uiSlice } from './uiSlice'
import { syncWorkspace, type SyncRoot } from './workspaceSync'
import { savesPreferences, workspaceSlice } from './workspaceSlice'

const listener = createListenerMiddleware()
const listen = listener.startListening.withTypes<SyncRoot, ThunkDispatch<SyncRoot, unknown, UnknownAction>>()

listen({
  actionCreator: toggleTheme,
  effect: (_, l) => {
    const theme = l.getState().ui.theme
    document.documentElement.dataset.theme = theme
    writeStored(STORAGE.theme, theme)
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
    middleware: (m) => m().prepend(listener.middleware).concat(api.middleware),
  })

export type AppStore = ReturnType<typeof createStore>
export type RootState = ReturnType<AppStore['getState']>
export type AppDispatch = AppStore['dispatch']
