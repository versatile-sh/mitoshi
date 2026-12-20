import { describe, expect, it } from 'vite-plus/test'
import {
  setThemePreference,
  toggleTheme,
  uiSlice,
  type UiState,
} from './uiSlice'

const start = (): UiState => uiSlice.reducer(undefined, { type: 'init' })

describe('ui state', () => {
  it('keeps no selection: the run, the job and the tab live in the url', () => {
    const keys = Object.keys(start())
    expect(keys).not.toContain('selectedJob')
    expect(keys).not.toContain('selectedRun')
    expect(keys).not.toContain('runFilters')
  })
})

describe('theme preference', () => {
  it('keeps "system" as a preference while the applied theme is resolved', () => {
    const ui = uiSlice.reducer(start(), setThemePreference('dark'))
    expect(ui.theme).toBe('dark')
    expect(ui.themePreference).toBe('dark')
    expect(uiSlice.reducer(ui, setThemePreference('system')).themePreference).toBe('system')
  })

  it('turns a toggle into an explicit preference', () => {
    const ui = uiSlice.reducer(start(), toggleTheme())
    expect(ui.themePreference).toBe(ui.theme)
  })
})
