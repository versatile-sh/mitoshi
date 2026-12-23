import type { ReactNode } from 'react'
import { useOpenPrsQuery } from './api'
import type { PrSummary } from './types'

const MAX_IN_FLIGHT = 6

export type RepoPrs = {
  repo: string
  prs: PrSummary[]
  fetching: boolean
  pending: boolean
  failed: unknown
  retry: () => void
}

const NONE: readonly RepoPrs[] = []

type GatherProps = {
  repos: readonly string[]
  slices?: readonly RepoPrs[]
  children: (slices: readonly RepoPrs[]) => ReactNode
}

/** The open pull requests of several repositories, asked for a few repositories at a time. */
export const GatherPrs = ({ repos, slices = NONE, children }: GatherProps) => {
  const [repo, ...rest] = repos
  const busy = slices.filter((s) => s.fetching).length
  const query = useOpenPrsQuery({ repo: repo ?? '' }, { skip: repo === undefined || busy >= MAX_IN_FLIGHT })
  if (repo === undefined) return children(slices)
  const failed = query.isError && query.data === undefined ? query.error : null
  const slice: RepoPrs = {
    repo,
    prs: query.data ?? [],
    fetching: query.isLoading,
    pending: query.data === undefined && failed === null,
    failed,
    retry: () => void query.refetch(),
  }
  return (
    <GatherPrs repos={rest} slices={[...slices, slice]}>
      {children}
    </GatherPrs>
  )
}
