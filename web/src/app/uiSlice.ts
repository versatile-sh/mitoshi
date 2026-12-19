import { createSlice, type PayloadAction } from '@reduxjs/toolkit'
import type { LiveState } from '../api/live'
import { LAST_REPO_KEY, readStored } from './persist'

export type Theme = 'light' | 'dark'
export type ThemePreference = Theme | 'system'
export type StatusFilter = 'all' | 'running' | 'failed' | 'success'
export type RunFilter = { status: StatusFilter; search: string }
export type LiveInfo = { state: LiveState; at: number | null }

export const NO_FILTER: RunFilter = { status: 'all', search: '' }

export type PaletteScope = 'all' | 'repos'

export type UiState = {
  theme: Theme
  themePreference: ThemePreference
  runFilters: Record<string, RunFilter>
  repo: string
  sidebarCollapsed: boolean
  paletteOpen: boolean
  paletteScope: PaletteScope
  helpOpen: boolean
  drawerOpen: boolean
  live: LiveInfo
}

export const STORAGE = {
  theme: 'mitoshi-theme',
  sidebar: 'mitoshi-sidebar',
} as const

const initialTheme = (): Theme =>
  typeof document !== 'undefined' && document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light'

const initialPreference = (): ThemePreference => {
  const stored = readStored(STORAGE.theme)
  return stored === 'light' || stored === 'dark' ? stored : 'system'
}

const systemTheme = (): Theme =>
  typeof matchMedia === 'function' && matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'

const initialState = (): UiState => ({
  theme: initialTheme(),
  themePreference: initialPreference(),
  runFilters: {},
  repo: readStored(LAST_REPO_KEY) ?? '',
  sidebarCollapsed: readStored(STORAGE.sidebar) === 'collapsed',
  paletteOpen: false,
  paletteScope: 'all',
  helpOpen: false,
  drawerOpen: false,
  live: { state: 'connecting', at: null },
})

export const uiSlice = createSlice({
  name: 'ui',
  initialState: initialState(),
  reducers: {
    toggleTheme: (s) => {
      s.theme = s.theme === 'dark' ? 'light' : 'dark'
      s.themePreference = s.theme
    },
    setThemePreference: {
      reducer: (s, a: PayloadAction<{ preference: ThemePreference; theme: Theme }>) => {
        s.themePreference = a.payload.preference
        s.theme = a.payload.theme
      },
      prepare: (preference: ThemePreference) => ({
        payload: { preference, theme: preference === 'system' ? systemTheme() : preference },
      }),
    },
    setRunFilter: (s, a: PayloadAction<{ repo: string } & Partial<RunFilter>>) => {
      const { repo, ...patch } = a.payload
      s.runFilters[repo] = { ...(s.runFilters[repo] ?? NO_FILTER), ...patch }
    },
    setRepo: (s, a: PayloadAction<string>) => {
      s.repo = a.payload
    },
    toggleSidebar: (s) => {
      s.sidebarCollapsed = !s.sidebarCollapsed
    },
    setPalette: (s, a: PayloadAction<boolean>) => {
      s.paletteOpen = a.payload
      if (a.payload) s.paletteScope = 'all'
    },
    openRepoPalette: (s) => {
      s.paletteOpen = true
      s.paletteScope = 'repos'
    },
    setHelp: (s, a: PayloadAction<boolean>) => {
      s.helpOpen = a.payload
    },
    setDrawer: (s, a: PayloadAction<boolean>) => {
      s.drawerOpen = a.payload
    },
    setLive: (s, a: PayloadAction<LiveInfo>) => {
      s.live = a.payload
    },
  },
})

export const {
  toggleTheme,
  setThemePreference,
  setRunFilter,
  setRepo,
  toggleSidebar,
  setPalette,
  openRepoPalette,
  setHelp,
  setDrawer,
  setLive,
} = uiSlice.actions

/** The status and search filter of one repository's runs; every repository starts unfiltered. */
export const selectRunFilter = (s: { ui: UiState }, repo: string): RunFilter =>
  s.ui.runFilters[repo] ?? NO_FILTER
