import { createSlice, current, type PayloadAction } from '@reduxjs/toolkit'
import {
  emptyPreferences,
  isEmpty,
  isSameAs,
  readPreferences,
  toggleFavourite as flipFavourite,
  type Preferences,
} from '../lib/workspace'
import { isRecord } from '../lib/record'
import { readList, readStored } from './persist'

export type SyncState = 'idle' | 'saving' | 'error'

/** The preferences as this window has them. `dirty` while a change waits to be saved, `hasNewBoards` when it is one of the dashboards, `isAnswered` once the server said what it has, `rev` counts the changes made here. */
export type WorkspaceState = {
  prefs: Preferences
  remote: boolean
  dirty: boolean
  hasNewBoards: boolean
  isAnswered: boolean
  rev: number
  sync: SyncState
}

export const WORKSPACE_STORAGE = {
  prefs: 'mitoshi-workspace',
  legacyPins: 'mitoshi-pins',
  legacyLens: 'mitoshi-lens',
} as const

type Cached = { prefs: Preferences; dirty: boolean }

const cached = (): Cached => {
  const raw = readStored(WORKSPACE_STORAGE.prefs)
  if (raw !== null) {
    try {
      const doc: unknown = JSON.parse(raw)
      const prefs = readPreferences(doc)
      if (prefs !== null) return { prefs, dirty: isRecord(doc) && doc['unsaved'] === true }
    } catch {
      return { prefs: emptyPreferences(), dirty: false }
    }
  }
  const pins = readPreferences({ favourites: readList(WORKSPACE_STORAGE.legacyPins) })
  return { prefs: pins ?? emptyPreferences(), dirty: false }
}

/** The workspace as this device has it; `dirty` when the last change here never reached the server, which then gets it with its first answer. */
export const initialWorkspace = (): WorkspaceState => {
  const { prefs, dirty } = cached()
  return { prefs, dirty, hasNewBoards: dirty, isAnswered: false, remote: false, rev: 0, sync: 'idle' }
}

const touch = (s: WorkspaceState): void => {
  s.dirty = true
  s.rev += 1
}

const adopt = (s: WorkspaceState, prefs: Preferences): void => {
  s.dirty = false
  s.hasNewBoards = false
  if (!isSameAs(current(s.prefs), prefs)) s.prefs = prefs
}

export const workspaceSlice = createSlice({
  name: 'workspace',
  initialState: initialWorkspace(),
  reducers: {
    hydrate: (s, { payload }: PayloadAction<Preferences>) => {
      const isFirst = !s.isAnswered
      const isOurs = s.rev > 0 || payload.updated_at === s.prefs.updated_at
      s.isAnswered = true
      if (s.dirty && isOurs) return
      if (payload.updated_at !== undefined) {
        adopt(s, isFirst ? payload : { ...payload, org: s.prefs.org })
        return
      }
      if (isEmpty(s.prefs)) return
      s.hasNewBoards = true
      touch(s)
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
    setBoards: (s, a: PayloadAction<Record<string, unknown>>) => {
      s.prefs.boards = a.payload
      s.hasNewBoards = true
      touch(s)
    },
    syncStarted: (s) => {
      s.sync = 'saving'
    },
    syncSaved: (s, a: PayloadAction<{ rev: number; updatedAt?: string }>) => {
      s.sync = 'idle'
      if (s.rev === a.payload.rev) {
        s.dirty = false
        s.hasNewBoards = false
      }
      if (a.payload.updatedAt !== undefined) s.prefs.updated_at = a.payload.updatedAt
    },
    syncFailed: (s) => {
      s.sync = 'error'
    },
  },
})

export const { hydrate, setRemote, setOrg, toggleFavourite, setBoards, syncStarted, syncSaved, syncFailed } =
  workspaceSlice.actions

export const savesPreferences = [hydrate, setOrg, toggleFavourite, setBoards] as const

export const selectFavourite = (s: { workspace: WorkspaceState }, repo: string): boolean =>
  s.workspace.prefs.favourites.some((r) => r.toLowerCase() === repo.toLowerCase())
