import { useMemo, useState } from 'react'
import { pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange, type TimeQuery } from '../../app/range'
import { useActiveOrg } from '../workspace/org'

/** What every page of the Performance group asks for: the time range, the organization, and one repository or workflow when the page is narrowed. */
export type WindowArg = TimeQuery & {
  org: string
  repo?: string | undefined
  workflow?: string | undefined
}

export const useWindowArg = (repo?: string, workflow?: string): WindowArg => {
  const time = useTimeRange()
  const org = useActiveOrg()
  return useMemo(
    () => ({ ...timeQuery(time), org, ...(repo ? { repo } : {}), ...(repo && workflow ? { workflow } : {}) }),
    [time, org, repo, workflow],
  )
}

/** Options that ask again while the server is still reading, and the function that says how much is left. */
export const usePending = () => {
  const [pending, setPending] = useState(0)
  const report = (left: number): void => {
    if (left !== pending) setPending(left)
  }
  return { options: { refetchOnMountOrArgChange: 60, ...pendingPoll(pending) }, report }
}
