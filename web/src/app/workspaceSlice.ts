import { createSlice, nanoid, type PayloadAction } from '@reduxjs/toolkit'
import {
  ALL_LENS,
  emptyPreferences,
  isEmpty,
  readLens,
  readPreferences,
  removeCategory as dropCategory,
  toggleFavourite as flipFavourite,
  upsertCategory,
  type CategoryDraft,
  type Lens,
  type Preferences,
} from '../lib/workspace'
import { readList, readStored } from './persist'

export type SyncState = 'idle' | 'saving' | 'error'

export type WorkspaceState = {
  prefs: Preferences
  lens: Lens
  remote: boolean
  dirty: boolean
  rev: number
  sync: SyncState
  browserOpen: boolean
  editor: { open: boolean; id: string | null }
}

export const WORKSPACE_STORAGE = {
  prefs: 'mitoshi-workspace',
  lens: 'mitoshi-lens',
  legacyPins: 'mitoshi-pins',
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
  lens: readLens(readStored(WORKSPACE_STORAGE.lens)),
  remote: false,
  dirty: false,
  rev: 0,
  sync: 'idle',
  browserOpen: false,
  editor: { open: false, id: null },
})

const touch = (s: WorkspaceState): void => {
  s.dirty = true
  s.rev += 1
}

export type CategoryInput = Omit<CategoryDraft, 'id'> & { id?: string }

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
      if (s.prefs.org === a.payload && s.lens.kind === 'all') return
      s.prefs.org = a.payload
      s.lens = ALL_LENS
      touch(s)
    },
    toggleFavourite: (s, a: PayloadAction<string>) => {
      s.prefs = flipFavourite(s.prefs, a.payload)
      touch(s)
    },
    saveCategory: {
      reducer: (s, a: PayloadAction<CategoryDraft>) => {
        s.prefs = upsertCategory(s.prefs, a.payload)
        touch(s)
      },
      prepare: (input: CategoryInput) => ({ payload: { ...input, id: input.id ?? nanoid(10) } }),
    },
    removeCategory: (s, a: PayloadAction<string>) => {
      s.prefs = dropCategory(s.prefs, a.payload)
      if (s.lens.kind === 'category' && s.lens.id === a.payload) s.lens = ALL_LENS
      touch(s)
    },
    setLens: (s, a: PayloadAction<Lens>) => {
      s.lens = a.payload
    },
    openBrowser: (s) => {
      s.browserOpen = true
    },
    closeBrowser: (s) => {
      s.browserOpen = false
    },
    openEditor: (s, a: PayloadAction<string | null>) => {
      s.editor = { open: true, id: a.payload }
    },
    closeEditor: (s) => {
      s.editor = { open: false, id: s.editor.id }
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
  saveCategory,
  removeCategory,
  setLens,
  openBrowser,
  closeBrowser,
  openEditor,
  closeEditor,
  syncStarted,
  syncSaved,
  syncFailed,
} = workspaceSlice.actions

export const savesPreferences = [hydrate, setOrg, toggleFavourite, saveCategory, removeCategory] as const

export const selectFavourite = (s: { workspace: WorkspaceState }, repo: string): boolean =>
  s.workspace.prefs.favourites.some((r) => r.toLowerCase() === repo.toLowerCase())
