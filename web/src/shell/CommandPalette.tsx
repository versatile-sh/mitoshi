import { useEffect, useMemo, useState } from 'react'
import { useRunQuery, useRunsQuery } from '../api/api'
import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector, useCurrentRoute } from '../app/hooks'
import { useRefreshNow } from '../app/refresh'
import { setTimeRange } from '../app/range'
import { go } from '../app/navigate'
import { parseRoute, repoOf } from '../app/route'
import { setHelp, setPalette, setRepo, toggleSidebar, toggleTheme } from '../app/uiSlice'
import { selectFavourite, toggleFavourite } from '../app/workspaceSlice'
import { openAssistant } from '../features/assistant/panel'
import { useRepoList } from '../features/fleet/api'
import { useOverview } from '../features/overview/api'
import { useActiveOrg, useFavouriteRepos, useOrgs, useSwitchOrg } from '../features/workspace/org'
import { copyText } from '../lib/clipboard'
import { whenIdle } from '../lib/idle'
import { MOTION } from '../lib/motion'
import { Palette, useLinger, Kbd, type PaletteItem } from '../ui'
import type { KeyboardEvent } from 'react'
import type { RunSummary } from '../model/types'
import { buildItems, searchItems, type PaletteContext, type PaletteHandlers } from './palette'
import { sessionOf } from './session'
import { useViewport } from './useViewport'

const RUN_SOURCES = 5
const RUNS_PER_SOURCE = 50
const NONE: PaletteItem[] = []
const NO_RUNS: RunSummary[] = []

/** The repositories whose recent runs the palette lists: the current one, the favourites, then the first followed ones. */
export const runSources = (repo: string, favourites: string[], repos: string[]): string[] =>
  [...new Set([repo, ...favourites, ...repos].filter(Boolean))].slice(0, RUN_SOURCES)

const useRunsOf = (open: boolean, repo: string | undefined): RunSummary[] =>
  useRunsQuery({ repo: repo ?? '' }, { skip: !open || repo === undefined }).data ?? NO_RUNS

const useRecentRuns = (open: boolean, sources: string[]): RunSummary[] => {
  const a = useRunsOf(open, sources[0])
  const b = useRunsOf(open, sources[1])
  const c = useRunsOf(open, sources[2])
  const d = useRunsOf(open, sources[3])
  const e = useRunsOf(open, sources[4])
  return useMemo(() => [a, b, c, d, e].flatMap((runs) => runs.slice(0, RUNS_PER_SOURCE)), [a, b, c, d, e])
}

/** The search over every page, repository, run and action; what it lists is built once per opening, and a key only ranks it again. */
export const CommandPalette = () => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const open = useAppSelector((s) => s.ui.paletteOpen)
  const remembered = useAppSelector((s) => s.ui.repo)
  const dark = useAppSelector((s) => s.ui.theme) === 'dark'
  const route = useCurrentRoute()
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

  useEffect(function fetchAhead() {
    return whenIdle(Palette.preload)
  }, [])

  const handlers = useMemo<PaletteHandlers>(
    () => ({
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
    }),
    [dispatch, switchOrg, refresh, run],
  )
  const { isAdmin, ai } = sessionOf(config)
  const hasAnalysis = run !== undefined
  const healths = overview?.repos
  const ctx = useMemo<PaletteContext>(() => {
    const health = new Map((healths ?? []).map((r) => [r.repo, r.health]))
    return {
      repos,
      runs: reposOnly ? NO_RUNS : runs,
      favourites,
      reposOnly,
      repoMark: (r) => <span className={`health-dot is-${health.get(r) ?? 'unknown'}`} aria-hidden />,
      repo,
      orgs,
      org,
      isAdmin,
      ai,
      dark,
      favourite,
      hasAnalysis,
      collapsible: wide,
    }
  }, [
    repos,
    runs,
    favourites,
    reposOnly,
    healths,
    repo,
    orgs,
    org,
    isAdmin,
    ai,
    dark,
    favourite,
    hasAnalysis,
    wide,
  ])
  const items = useMemo(() => (shown ? buildItems(ctx, handlers) : NONE), [shown, ctx, handlers])
  const found = useMemo(
    () => (shown ? searchItems(items, query, ctx, handlers) : NONE),
    [shown, items, query, ctx, handlers],
  )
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
        reposOnly
          ? 'Search repositories'
          : 'Search a repository, run (ci #69), pull request, page or action, or paste a GitHub link'
      }
      query={query}
      onQuery={setQuery}
      items={found}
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
