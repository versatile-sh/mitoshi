import { poll, useSyncQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { useActiveOrg } from '../workspace/org'
import { gapOf, haltOf, type EmptyGap, type Halt } from './budget'

const HALT_POLL_MS = 30_000

/** Whether fetching is held by Mitoshi's background share or GitHub's limit, and what an empty list should say about it. */
export const useHalt = (): { halt: Halt | null; gap: EmptyGap | null } => {
  const { mode } = useConfig()
  const org = useActiveOrg()
  const sync = useSyncQuery({ org }, { skip: mode === 'demo', ...poll(HALT_POLL_MS) })
  return { halt: haltOf(sync.data), gap: gapOf(sync.data) }
}
