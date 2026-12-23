import { useMemo, useState } from 'react'
import { pageOf, useLazyPrsPageQuery, usePrsPageQuery, type PagedState } from './api'
import { joinPages } from './derive'
import type { PrPage, PrSummary } from './types'

const NONE: PrSummary[] = []

/** The pull requests of a repository in one state while they are `wanted`: the newest page, and the older ones that `more` brings. */
export const usePrPages = (repo: string, state: PagedState, wanted: boolean) => {
  const { data, error, isError, refetch } = usePrsPageQuery(pageOf(repo, state), { skip: !wanted || !repo })
  const [read] = useLazyPrsPageQuery()
  const [older, setOlder] = useState<PrPage | null>(null)
  const last = older ?? data
  const prs = useMemo(
    () => (older ? joinPages(data?.prs ?? NONE, older.prs) : (data?.prs ?? NONE)),
    [data, older],
  )
  const more = async (): Promise<void> => {
    if (last?.next === undefined) return
    const page = await read({ ...pageOf(repo, state), cursor: last.next }, true).unwrap()
    setOlder((was) => ({ ...page, prs: joinPages(was?.prs ?? NONE, page.prs) }))
  }
  return {
    state,
    wanted,
    prs,
    isHere: data !== undefined,
    isError,
    error,
    refetch,
    hasMore: last?.has_more ?? false,
    more,
  }
}
