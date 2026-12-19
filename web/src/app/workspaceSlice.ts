import { createSlice, type PayloadAction } from '@reduxjs/toolkit'
import {
  emptyPreferences,
  isEmpty,
  readPreferences,
  toggleFavourite as flipFavourite,
  type Preferences,
} from '../lib/workspace'
import { readList, readStored } from './persist'

export type SyncState = 'idle' | 'saving' | 'error'

export type BrowserOpener = 'switcher' | 'more'

export type WorkspaceState = {
  prefs: Preferences
  remote: boolean
  dirty: boolean
  rev: number
  sync: SyncState
  browserOpen: boolean
  browserFrom: BrowserOpener
}

export const WORKSPACE_STORAGE = {
  prefs: 'mitoshi-workspace',
  legacyPins: 'mitoshi-pins',
  legacyLens: 'mitoshi-lens',
} as const

const cached = (): Preferences => {
  const raw = readStored(WORKSPACE_STORAGE.prefs)
  if (raw !== null) {
    try {
      const read = readPreferences(JSON.parse(raw))
      if (read !== null) return read
    } catch {
      return emptyPreferences()
    }
  }
  return readPreferences({ favourites: readList(WORKSPACE_STORAGE.legacyPins) }) ?? emptyPreferences()
}

export const initialWorkspace = (): WorkspaceState => ({
  prefs: cached(),
  remote: false,
  dirty: false,
  rev: 0,
  sync: 'idle',
  browserOpen: false,
  browserFrom: 'switcher',
})

const touch = (s: WorkspaceState): void => {
  s.dirty = true
  s.rev += 1
}

export const workspaceSlice = createSlice({
  name: 'workspace',
  initialState: initialWorkspace(),
  reducers: {
    hydrate: (s, a: PayloadAction<Preferences>) => {
      if (s.dirty) return
      if (a.payload.updated_at === undefined) {
        if (!isEmpty(s.prefs)) touch(s)
        return
      }
      s.prefs = a.payload
    },
    setRemote: (s, a: PayloadAction<boolean>) => {
      s.remote = a.payload
    },
    setOrg: (s, a: PayloadAction<string>) => {
      if (s.prefs.org === a.payload) return
      s.prefs.org = a.payload
      touch(s)
    },
    toggleFavourite: (s, a: PayloadAction<string>) => {
      s.prefs = flipFavourite(s.prefs, a.payload)
      touch(s)
    },
    openBrowser: (s, a: PayloadAction<BrowserOpener | undefined>) => {
      s.browserOpen = true
      s.browserFrom = a.payload ?? 'switcher'
    },
    closeBrowser: (s) => {
      s.browserOpen = false
    },
    syncStarted: (s) => {
      s.sync = 'saving'
    },
    syncSaved: (s, a: PayloadAction<{ rev: number; updatedAt?: string }>) => {
      s.sync = 'idle'
      if (s.rev === a.payload.rev) s.dirty = false
      if (a.payload.updatedAt !== undefined) s.prefs.updated_at = a.payload.updatedAt
    },
    syncFailed: (s) => {
      s.sync = 'error'
    },
  },
})

export const {
  hydrate,
  setRemote,
  setOrg,
  toggleFavourite,
  openBrowser,
  closeBrowser,
  syncStarted,
  syncSaved,
  syncFailed,
} = workspaceSlice.actions

export const savesPreferences = [hydrate, setOrg, toggleFavourite] as const

export const selectFavourite = (s: { workspace: WorkspaceState }, repo: string): boolean =>
  s.workspace.prefs.favourites.some((r) => r.toLowerCase() === repo.toLowerCase())
