import type { ListenerEffectAPI, ThunkDispatch, UnknownAction } from '@reduxjs/toolkit'
import { savePreferences, savingPreferences } from '../features/workspace/api'
import { bodyOf } from '../lib/workspace'
import { writeStored } from './persist'
import type { UiState } from './uiSlice'
import {
  WORKSPACE_STORAGE,
  hydrate,
  syncFailed,
  syncSaved,
  syncStarted,
  type WorkspaceState,
} from './workspaceSlice'

export type SyncRoot = { ui: UiState; workspace: WorkspaceState }
export type SyncApi = ListenerEffectAPI<SyncRoot, ThunkDispatch<SyncRoot, unknown, UnknownAction>>

export const SAVE_DELAY_MS = 600

const AGAIN_MS = [2000, 8000]

/** Keeps the workspace on this device, so the next load paints it before the server answers. What the server does not have yet is marked, so that its older answer does not replace it then. */
export const persistWorkspace = ({ prefs, remote, dirty }: WorkspaceState): void => {
  writeStored(WORKSPACE_STORAGE.prefs, JSON.stringify(remote && dirty ? { ...prefs, unsaved: true } : prefs))
  writeStored(WORKSPACE_STORAGE.legacyPins, null)
  writeStored(WORKSPACE_STORAGE.legacyLens, null)
}

const attempt = async (l: SyncApi, waits: number[]): Promise<void> => {
  const [wait, ...rest] = waits
  if (wait === undefined) {
    l.dispatch(syncFailed())
    return
  }
  await l.delay(wait)
  await l.pause(Promise.resolve(l.dispatch(savingPreferences())))
  const { remote, dirty, hasNewBoards, rev, prefs } = l.getState().workspace
  if (!remote || !dirty) return
  l.dispatch(syncStarted())
  const res = await l.dispatch(savePreferences(bodyOf(prefs, hasNewBoards)))
  if ('error' in res) {
    await attempt(l, rest)
    return
  }
  const { data } = res
  l.dispatch(syncSaved({ rev, ...(data?.updated_at ? { updatedAt: data.updated_at } : {}) }))
  if (data?.updated_at) l.dispatch(hydrate(data))
  persistWorkspace(l.getState().workspace)
}

/** Stores a change on this device at once and on the server too when it is one of the dashboards, else after a quiet moment, retrying twice; a new change cancels the wait. What the server answers is taken over, with what another window saved meanwhile. */
export const syncWorkspace = async (_: unknown, l: SyncApi): Promise<void> => {
  const { workspace } = l.getState()
  persistWorkspace(workspace)
  l.cancelActiveListeners()
  await attempt(l, [workspace.hasNewBoards ? 0 : SAVE_DELAY_MS, ...AGAIN_MS])
}
