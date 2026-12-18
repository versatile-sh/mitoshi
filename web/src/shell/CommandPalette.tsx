import { useState } from 'react'
import { useRunQuery } from '../api/api'
import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { setTimeRange } from '../app/range'
import { go } from '../app/navigate'
import { parseRoute, repoOf, useHash } from '../app/route'
import { setHelp, setPalette, setRepo, toggleSidebar, togglePin, toggleTheme } from '../app/uiSlice'
import { useRepoList } from '../features/fleet/api'
import { MOTION } from '../lib/motion'
import { Palette, useLinger } from '../ui'
import { buildItems, searchItems, type PaletteHandlers } from './palette'
import { useRefreshNow } from './refresh'
import { sessionOf } from './session'
import { useViewport } from './useViewport'

export const CommandPalette = () => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const open = useAppSelector((s) => s.ui.paletteOpen)
  const remembered = useAppSelector((s) => s.ui.repo)
  const pins = useAppSelector((s) => s.ui.pins)
  const dark = useAppSelector((s) => s.ui.theme) === 'dark'
  const route = parseRoute(useHash(), remembered)
  const repos = useRepoList()
  const refresh = useRefreshNow()
  const wide = useViewport() === 'wide'
  const [query, setQuery] = useState('')
  const shown = useLinger(open, MOTION.out)
  if (!shown && query !== '') setQuery('')
  const repo = repoOf(route) || remembered
  const key = route.name === 'run' ? { repo: route.repo, id: route.id, attempt: route.attempt } : null
  const { currentData: run } = useRunQuery(key ?? { repo: '', id: 0, attempt: 0 }, {
    skip: !open || key === null,
  })

  const handlers: PaletteHandlers = {
    go: (hash) => {
      const to = parseRoute(hash, remembered)
      const r = repoOf(to)
      if (r) dispatch(setRepo(r))
      go(hash)
    },
    toggleTheme: () => dispatch(toggleTheme()),
    togglePin: (r) => dispatch(togglePin(r)),
    toggleSidebar: () => dispatch(toggleSidebar()),
    copyAnalysis: () => {
      if (run) void navigator.clipboard.writeText(JSON.stringify(run.analysis, null, 2))
    },
    showHelp: () => dispatch(setHelp(true)),
    refresh,
    setRange: (preset) => setTimeRange({ kind: 'preset', preset }),
  }
  const ctx = {
    repos,
    repo,
    isAdmin: sessionOf(config).isAdmin,
    dark,
    pinned: pins.includes(repo),
    hasAnalysis: run !== undefined,
    collapsible: wide,
  }
  const close = () => dispatch(setPalette(false))
  return (
    <Palette
      open={open}
      onClose={close}
      label="Command palette"
      placeholder="Jump to a repository, run #, pull request #, page or action"
      query={query}
      onQuery={setQuery}
      items={shown ? searchItems(buildItems(ctx, handlers), query, ctx, handlers) : []}
      emptyText="Nothing matches. Try a page name, a repository, or a run number."
    />
  )
}
