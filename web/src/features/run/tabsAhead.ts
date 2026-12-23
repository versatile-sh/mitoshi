import { useMemo } from 'react'
import { ahead, useAhead, type Aim, type Needed } from '../../api/ahead'
import type { RunKey } from '../../api/api'
import type { RunTab } from '../../app/route'
import type { RunView } from '../../model/types'
import { runExtrasApi } from './runExtrasApi'

const on = (tab: RunTab) => ({ tab })

/** What the tabs of a run ask for: the list of its artifacts, which only GitHub has. What downloads them waits until its tab is open. */
export const runTabs = (key: RunKey, provider: string | undefined): Needed => {
  const needed =
    provider === 'github' ? [ahead(runExtrasApi.endpoints.runArtifacts, key, on('artifacts'))] : []
  return () => needed
}

/** Keeps what the other tabs of a run show ready while its page is open. */
export const useTabsAhead = ({ repo, id, attempt }: RunKey, view: RunView | undefined): Aim => {
  const provider = view?.run.provider
  return useAhead(useMemo(() => runTabs({ repo, id, attempt }, provider), [repo, id, attempt, provider]))
}
