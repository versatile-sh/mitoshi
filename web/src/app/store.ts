import { configureStore, createListenerMiddleware, isAnyOf } from '@reduxjs/toolkit'
import { api } from '../api/api'
import { writeStored } from './persist'
import {
  dismissWelcome,
  STORAGE,
  toggleSidebar,
  togglePin,
  toggleTheme,
  uiSlice,
  type UiState,
} from './uiSlice'

const listener = createListenerMiddleware()
const listen = listener.startListening.withTypes<{ ui: UiState }>()

listen({
  actionCreator: toggleTheme,
  effect: (_, l) => {
    const theme = l.getState().ui.theme
    document.documentElement.dataset.theme = theme
    writeStored(STORAGE.theme, theme)
  },
})

listen({
  matcher: isAnyOf(toggleSidebar, togglePin, dismissWelcome),
  effect: (_, l) => {
    const ui = l.getState().ui
    writeStored(STORAGE.sidebar, ui.sidebarCollapsed ? 'collapsed' : null)
    writeStored(STORAGE.pins, JSON.stringify(ui.pins))
    writeStored(STORAGE.welcome, ui.welcomeDismissed ? '1' : null)
  },
})

export const createStore = () =>
  configureStore({
    reducer: { [api.reducerPath]: api.reducer, ui: uiSlice.reducer },
    middleware: (m) => m().prepend(listener.middleware).concat(api.middleware),
  })

export type AppStore = ReturnType<typeof createStore>
export type RootState = ReturnType<AppStore['getState']>
export type AppDispatch = AppStore['dispatch']
