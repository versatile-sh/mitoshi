import { describe, expect, it } from 'vite-plus/test'
import {
  NO_FILTER,
  selectRunFilter,
  setRunFilter,
  setThemePreference,
  toggleTheme,
  uiSlice,
  type UiState,
} from './uiSlice'

const start = (): UiState => uiSlice.reducer(undefined, { type: 'init' })

const view = (ui: UiState) => ({ ui })

describe('ui state', () => {
  it('keeps no selection: the run, the job and the tab live in the url', () => {
    const keys = Object.keys(start())
    expect(keys).not.toContain('selectedJob')
    expect(keys).not.toContain('selectedRun')
  })
})

describe('run filters', () => {
  it('start unfiltered for every repository', () => {
    expect(selectRunFilter(view(start()), 'o/a')).toBe(NO_FILTER)
  })

  it('belong to one repository, so a search in one never filters another', () => {
    let ui = start()
    ui = uiSlice.reducer(ui, setRunFilter({ repo: 'o/a', search: 'deploy' }))
    ui = uiSlice.reducer(ui, setRunFilter({ repo: 'o/a', status: 'failed' }))
    expect(selectRunFilter(view(ui), 'o/a')).toEqual({ status: 'failed', search: 'deploy' })
    expect(selectRunFilter(view(ui), 'o/b')).toBe(NO_FILTER)
  })

  it('change one field and keep the other', () => {
    let ui = uiSlice.reducer(start(), setRunFilter({ repo: 'o/a', status: 'running' }))
    ui = uiSlice.reducer(ui, setRunFilter({ repo: 'o/a', search: 'x' }))
    expect(selectRunFilter(view(ui), 'o/a')).toEqual({ status: 'running', search: 'x' })
  })

  it('return the same object while nothing changes, so selectors do not rerender', () => {
    const ui = uiSlice.reducer(start(), setRunFilter({ repo: 'o/a', search: 'x' }))
    expect(selectRunFilter(view(ui), 'o/a')).toBe(selectRunFilter(view(ui), 'o/a'))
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
