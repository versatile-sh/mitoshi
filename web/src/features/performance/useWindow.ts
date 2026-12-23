import { useMemo, useState } from 'react'
import { poll } from '../../api/api'
import { timeQuery, useTimeRange, type TimeQuery } from '../../app/range'
import { useActiveOrg } from '../workspace/org'
import { askAgainIn, type Reads } from './reads'

/** What every page of the Performance group asks for: the time range, the organization, and the one repository, workflow and branch type the page is narrowed to. */
export type WindowArg = TimeQuery & {
  org: string
  repo?: string | undefined
  workflow?: string | undefined
  ref?: string | undefined
}

export const useWindowArg = (repo?: string, workflow?: string, ref?: string): WindowArg => {
  const time = useTimeRange()
  const org = useActiveOrg()
  return useMemo(
    () => ({
      ...timeQuery(time),
      org,
      ...(repo ? { repo } : {}),
      ...(workflow ? { workflow } : {}),
      ...(ref ? { ref } : {}),
    }),
    [time, org, repo, workflow, ref],
  )
}

/** Options that ask again while the server is still reading, and when it tries again what it could not read; and the function that says how much is left and how the reads went. */
export const usePending = () => {
  const [wait, setWait] = useState(0)
  const report = (left: number, ...reads: readonly (Reads | undefined)[]): void => {
    const next = askAgainIn(left, reads)
    if (next !== wait) setWait(next)
  }
  return { options: { refetchOnMountOrArgChange: 60, ...(wait > 0 ? poll(wait) : {}) }, report }
}
