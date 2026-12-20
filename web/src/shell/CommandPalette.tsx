import { useState } from 'react'
import { useRunQuery, useRunsQuery } from '../api/api'
import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { useRefreshNow } from '../app/refresh'
import { setTimeRange } from '../app/range'
import { go } from '../app/navigate'
import { parseRoute, repoOf, useHash } from '../app/route'
import { setHelp, setPalette, setRepo, toggleSidebar, toggleTheme } from '../app/uiSlice'
import { selectFavourite, toggleFavourite } from '../app/workspaceSlice'
import { openAssistant } from '../features/assistant/panel'
import { useRepoList } from '../features/fleet/api'
import { useOverview } from '../features/overview/api'
import { useActiveOrg, useFavouriteRepos, useOrgs, useSwitchOrg } from '../features/workspace/org'
import { copyText } from '../lib/clipboard'
import { MOTION } from '../lib/motion'
import { Palette, useLinger, Kbd } from '../ui'
import type { KeyboardEvent } from 'react'
import type { RunSummary } from '../model/types'
import { buildItems, searchItems, type PaletteHandlers } from './palette'
import { sessionOf } from './session'
import { useViewport } from './useViewport'

const RUN_SOURCES = 5
const RUNS_PER_SOURCE = 50

/** The repositories whose recent runs the palette lists: the current one, the favourites, then the first followed ones. */
export const runSources = (repo: string, favourites: string[], repos: string[]): string[] => [
  ...new Set([repo, ...favourites, ...repos].filter(Boolean)),
].slice(0, RUN_SOURCES)

const useRunsOf = (open: boolean, repo: string | undefined): RunSummary[] =>
  useRunsQuery({ repo: repo ?? '' }, { skip: !open || repo === undefined }).data?.slice(0, RUNS_PER_SOURCE) ?? []

const useRecentRuns = (open: boolean, sources: string[]): RunSummary[] => [
  ...useRunsOf(open, sources[0]),
  ...useRunsOf(open, sources[1]),
  ...useRunsOf(open, sources[2]),
  ...useRunsOf(open, sources[3]),
  ...useRunsOf(open, sources[4]),
]

export const CommandPalette = () => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const open = useAppSelector((s) => s.ui.paletteOpen)
  const remembered = useAppSelector((s) => s.ui.repo)
  const dark = useAppSelector((s) => s.ui.theme) === 'dark'
  const route = parseRoute(useHash())
  const repos = useRepoList()
  const favourites = useFavouriteRepos()
  const reposOnly = useAppSelector((s) => s.ui.paletteScope) === 'repos'
  const { data: overview } = useOverview()
  const orgs = useOrgs()
  const org = useActiveOrg()
  const switchOrg = useSwitchOrg()
  const refresh = useRefreshNow()
  const wide = useViewport() === 'wide'
  const [query, setQuery] = useState('')
  const shown = useLinger(open, MOTION.out)
  if (!shown && query !== '') setQuery('')
  const repo = repoOf(route) || remembered
  const favourite = useAppSelector((s) => selectFavourite(s, repo))
  const runs = useRecentRuns(open, runSources(repo, favourites, repos))
  const key = route.name === 'run' ? { repo: route.repo, id: route.id, attempt: route.attempt } : null
  const { currentData: run } = useRunQuery(key ?? { repo: '', id: 0, attempt: 0 }, {
    skip: !open || key === null,
  })

  const handlers: PaletteHandlers = {
    go: (hash) => {
      const to = parseRoute(hash)
      const r = repoOf(to)
      if (r) dispatch(setRepo(r))
      go(hash)
    },
    toggleTheme: () => dispatch(toggleTheme()),
    toggleFavourite: (r) => dispatch(toggleFavourite(r)),
    switchOrg,
    toggleSidebar: () => dispatch(toggleSidebar()),
    copyAnalysis: () => {
      if (run) void copyText(JSON.stringify(run.analysis, null, 2))
    },
    showHelp: () => dispatch(setHelp(true)),
    askAssistant: openAssistant,
    refresh,
    setRange: (preset) => setTimeRange({ kind: 'preset', preset }),
  }
  const health = new Map((overview?.repos ?? []).map((r) => [r.repo, r.health]))
  const ctx = {
    repos,
    runs: reposOnly ? [] : runs,
    favourites,
    reposOnly,
    repoMark: (r: string) => <span className={`health-dot is-${health.get(r) ?? 'unknown'}`} aria-hidden />,
    repo,
    orgs,
    org,
    isAdmin: sessionOf(config).isAdmin,
    ai: sessionOf(config).ai,
    dark,
    favourite,
    hasAnalysis: run !== undefined,
    collapsible: wide,
  }
  const close = () => dispatch(setPalette(false))
  const onItemKey = (e: KeyboardEvent<HTMLElement>, highlighted: string | null) => {
    if (e.altKey && e.code === 'KeyS' && highlighted?.startsWith('repo:')) {
      e.preventDefault()
      dispatch(toggleFavourite(highlighted.slice('repo:'.length)))
    }
  }
  return (
    <Palette
      open={open}
      onClose={close}
      label="Command palette"
      placeholder={
        reposOnly ? 'Search repositories' : 'Search a repository, run (ci #69), pull request, page or action, or paste a GitHub link'
      }
      query={query}
      onQuery={setQuery}
      items={shown ? searchItems(buildItems(ctx, handlers), query, ctx, handlers) : []}
      emptyText="Nothing matches. Try a page name, a repository, a run like ci #69, or a GitHub link."
      onItemKey={onItemKey}
      foot={(highlighted) =>
        highlighted?.startsWith('repo:') ? (
          <span className="browse-foot">
            <Kbd>Alt</Kbd> <Kbd>S</Kbd> favourite
          </span>
        ) : null
      }
    />
  )
}
