import { createSlice, type PayloadAction } from '@reduxjs/toolkit'

export type Theme = 'light' | 'dark'
export type StatusFilter = 'all' | 'running' | 'failed' | 'success'

export type UiState = {
  theme: Theme
  statusFilter: StatusFilter
  search: string
  selectedJob: number | null
  repo: string
}

const initialTheme = (): Theme => (document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light')

const initialState: UiState = {
  theme: initialTheme(),
  statusFilter: 'all',
  search: '',
  selectedJob: null,
  repo: '',
}

export const uiSlice = createSlice({
  name: 'ui',
  initialState,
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
  },
})

export const { toggleTheme, setStatusFilter, setSearch, selectJob, setRepo } = uiSlice.actions
