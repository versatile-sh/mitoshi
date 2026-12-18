import type { ListenerEffectAPI, ThunkDispatch, UnknownAction } from '@reduxjs/toolkit'
import { savePreferences } from '../features/workspace/api'
import { lensKey } from '../lib/workspace'
import { writeStored } from './persist'
import type { UiState } from './uiSlice'
import { WORKSPACE_STORAGE, syncFailed, syncSaved, syncStarted, type WorkspaceState } from './workspaceSlice'

export type SyncRoot = { ui: UiState; workspace: WorkspaceState }
export type SyncApi = ListenerEffectAPI<SyncRoot, ThunkDispatch<SyncRoot, unknown, UnknownAction>>

export const SAVE_DELAY_MS = 600

const ATTEMPTS_MS = [SAVE_DELAY_MS, 2000, 8000]

/** Keeps the workspace on this device, so the next load paints it before the server answers. */
export const persistWorkspace = (w: WorkspaceState): void => {
  writeStored(WORKSPACE_STORAGE.prefs, JSON.stringify(w.prefs))
  writeStored(WORKSPACE_STORAGE.lens, lensKey(w.lens))
  writeStored(WORKSPACE_STORAGE.legacyPins, null)
}

const attempt = async (l: SyncApi, waits: number[]): Promise<void> => {
  const [wait, ...rest] = waits
  if (wait === undefined) {
    l.dispatch(syncFailed())
    return
  }
  await l.delay(wait)
  const { remote, dirty, rev, prefs } = l.getState().workspace
  if (!remote || !dirty) return
  l.dispatch(syncStarted())
  const res = await l.dispatch(savePreferences.initiate(prefs, { track: false }))
  if ('error' in res) await attempt(l, rest)
  else l.dispatch(syncSaved({ rev, ...(res.data?.updated_at ? { updatedAt: res.data.updated_at } : {}) }))
}

/** Stores a change on this device at once and on the server after a quiet moment, retrying twice; a new change cancels the wait. */
export const syncWorkspace = async (_: unknown, l: SyncApi): Promise<void> => {
  persistWorkspace(l.getState().workspace)
  l.cancelActiveListeners()
  await attempt(l, ATTEMPTS_MS)
}
