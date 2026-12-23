import { useMemo } from 'react'
import { ahead, useAhead, type Needed } from '../../api/ahead'
import type { RunKey } from '../../api/api'
import type { RunView } from '../../model/types'
import { runExtrasApi } from './runExtrasApi'

/** What the tabs of a run ask for: the list of its artifacts, which only GitHub has. What downloads them waits for its tab. */
export const runTabs = (key: RunKey, provider: string | undefined): Needed => {
  const needed =
    provider === 'github' ? [ahead(runExtrasApi.endpoints.runArtifacts, key, { ofGitHub: true })] : []
  return () => needed
}

/** Keeps what the other tabs of a run show ready while its page is open. */
export const useTabsAhead = ({ repo, id, attempt }: RunKey, view: RunView | undefined): void => {
  const provider = view?.run.provider
  useAhead(useMemo(() => runTabs({ repo, id, attempt }, provider), [repo, id, attempt, provider]))
}
