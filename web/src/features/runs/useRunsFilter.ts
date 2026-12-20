import { useState } from 'react'
import { useCurrentRoute } from '../../app/hooks'
import { href, replaceHash, useAddressShown, type Route, type RunsView } from '../../app/route'
import type { StatusFilter } from './filter'

export type RunsFilter = {
  status: StatusFilter
  search: string
  setStatus: (status: StatusFilter) => void
  setSearch: (search: string) => void
  clear: () => void
}

const viewOf = (status: StatusFilter, q: string): RunsView => ({
  ...(status === 'all' ? {} : { status }),
  ...(q ? { q } : {}),
})

/** The status and search filter of a runs list, kept in the address so a link opens the list already filtered.
 * The text is held here as well, so typing never waits for the page to catch up with the address. */
export const useRunsFilter = (repo: string | null): RunsFilter => {
  const route = useCurrentRoute()
  const here = repo ? route.name === 'repo' && route.tab === 'runs' : route.name === 'runs' && !route.repo
  const status: StatusFilter = here && (route.name === 'repo' || route.name === 'runs') ? (route.status ?? 'all') : 'all'
  const routeText = here && (route.name === 'repo' || route.name === 'runs') ? (route.q ?? '') : ''
  const shown = useAddressShown()
  const [text, setText] = useState(routeText)
  if (shown && routeText !== text) setText(routeText)
  const open = (next: StatusFilter, q: string): void => {
    const view = viewOf(next, q)
    const target: Route = repo ? { name: 'repo', repo, tab: 'runs', ...view } : { name: 'runs', ...view }
    replaceHash(href(target))
  }
  return {
    status,
    search: text,
    setStatus: (next) => open(next, text),
    setSearch: (q) => {
      setText(q)
      open(status, q)
    },
    clear: () => {
      setText('')
      open('all', '')
    },
  }
}
