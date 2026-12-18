import { configureStore, createListenerMiddleware } from '@reduxjs/toolkit'
import { api } from '../api/api'
import { toggleTheme, uiSlice } from './uiSlice'

const listener = createListenerMiddleware()

listener.startListening.withTypes<{ ui: ReturnType<typeof uiSlice.reducer> }>()({
  actionCreator: toggleTheme,
  effect: (_, l) => {
    const theme = l.getState().ui.theme
    document.documentElement.dataset.theme = theme
    localStorage.setItem('va-theme', theme)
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
