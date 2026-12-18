import { createSlice, type PayloadAction } from '@reduxjs/toolkit'
import type { LiveState } from '../api/live'
import { readList, readStored } from './persist'

export type Theme = 'light' | 'dark'
export type StatusFilter = 'all' | 'running' | 'failed' | 'success'
export type LiveInfo = { state: LiveState; at: number | null }

export type UiState = {
  theme: Theme
  statusFilter: StatusFilter
  search: string
  selectedJob: number | null
  repo: string
  sidebarCollapsed: boolean
  pins: string[]
  welcomeDismissed: boolean
  paletteOpen: boolean
  helpOpen: boolean
  drawerOpen: boolean
  live: LiveInfo
}

export const STORAGE = {
  theme: 'va-theme',
  sidebar: 'va-sidebar',
  pins: 'va-pins',
  welcome: 'va-welcome',
} as const

const initialTheme = (): Theme => (document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light')

const initialState = (): UiState => ({
  theme: initialTheme(),
  statusFilter: 'all',
  search: '',
  selectedJob: null,
  repo: '',
  sidebarCollapsed: readStored(STORAGE.sidebar) === 'collapsed',
  pins: readList(STORAGE.pins),
  welcomeDismissed: readStored(STORAGE.welcome) === '1',
  paletteOpen: false,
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
    },
    setStatusFilter: (s, a: PayloadAction<StatusFilter>) => {
      s.statusFilter = a.payload
    },
    setSearch: (s, a: PayloadAction<string>) => {
      s.search = a.payload
    },
    selectJob: (s, a: PayloadAction<number | null>) => {
      s.selectedJob = a.payload
    },
    setRepo: (s, a: PayloadAction<string>) => {
      s.repo = a.payload
    },
    toggleSidebar: (s) => {
      s.sidebarCollapsed = !s.sidebarCollapsed
    },
    togglePin: (s, a: PayloadAction<string>) => {
      s.pins = s.pins.includes(a.payload) ? s.pins.filter((p) => p !== a.payload) : [...s.pins, a.payload]
    },
    dismissWelcome: (s) => {
      s.welcomeDismissed = true
    },
    setPalette: (s, a: PayloadAction<boolean>) => {
      s.paletteOpen = a.payload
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
  setStatusFilter,
  setSearch,
  selectJob,
  setRepo,
  toggleSidebar,
  togglePin,
  dismissWelcome,
  setPalette,
  setHelp,
  setDrawer,
  setLive,
} = uiSlice.actions
