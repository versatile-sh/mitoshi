import { href } from '../app/route'
import { ranges, rangeLabel, type Range } from '../app/range'
import type { PaletteItem } from '../ui'
import { navRoute, settingsItem, visibleSections } from './nav'

export type PaletteContext = {
  repos: string[]
  repo: string
  isAdmin: boolean
  dark: boolean
  pinned: boolean
  hasAnalysis: boolean
  collapsible: boolean
}

export type PaletteHandlers = {
  go: (hash: string) => void
  toggleTheme: () => void
  togglePin: (repo: string) => void
  toggleSidebar: () => void
  copyAnalysis: () => void
  showHelp: () => void
  refresh: () => void
  setRange: (r: Range) => void
}

export const LIMIT = 40

export const rank = (query: string, label: string, detail = ''): number | null => {
  const tokens = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (tokens.length === 0) return 0
  const head = label.toLowerCase()
  const tail = detail.toLowerCase()
  let score = 0
  for (const t of tokens) {
    const at = head.indexOf(t)
    if (at !== -1) score += at === 0 ? 0 : 1 + at / 100
    else {
      const rest = tail.indexOf(t)
      if (rest === -1) return null
      score += 10 + rest / 100
    }
  }
  return score
}

export const numericTarget = (query: string): number | null => {
  const m = /^#?(\d{1,15})$/.exec(query.trim())
  if (!m) return null
  const n = Number(m[1])
  return Number.isSafeInteger(n) && n > 0 ? n : null
}

export const buildItems = (ctx: PaletteContext, h: PaletteHandlers): PaletteItem[] => {
  const pages: PaletteItem[] = [...visibleSections(ctx.isAdmin).flatMap((s) => s.items), settingsItem].map(
    (i) => ({
      id: `page:${i.id}`,
      group: 'Pages',
      label: i.label,
      detail: i.description,
      icon: i.icon,
      onSelect: () => h.go(href(navRoute(i.id, ctx.repo))),
    }),
  )
  const repos: PaletteItem[] = ctx.repos.flatMap((r) => [
    {
      id: `repo:${r}`,
      group: 'Repositories',
      label: r,
      detail: 'Pipelines',
      icon: 'repo' as const,
      onSelect: () => h.go(href({ name: 'runs', repo: r })),
    },
    {
      id: `prs:${r}`,
      group: 'Repositories',
      label: `${r} pull requests`,
      detail: 'Pull requests',
      icon: 'pr' as const,
      onSelect: () => h.go(href({ name: 'prs', repo: r })),
    },
  ])
  const actions: PaletteItem[] = [
    {
      id: 'act:theme',
      group: 'Actions',
      label: ctx.dark ? 'Switch to light theme' : 'Switch to dark theme',
      icon: ctx.dark ? 'sun' : 'moon',
      onSelect: h.toggleTheme,
    },
    { id: 'act:refresh', group: 'Actions', label: 'Refresh data now', icon: 'refresh', onSelect: h.refresh },
    { id: 'act:help', group: 'Actions', label: 'Keyboard shortcuts', icon: 'keyboard', onSelect: h.showHelp },
    ...ranges.map((r) => ({
      id: `act:range:${r}`,
      group: 'Actions',
      label: `Time range: ${rangeLabel[r]}`,
      icon: 'clock' as const,
      onSelect: () => h.setRange(r),
    })),
  ]
  if (ctx.collapsible)
    actions.push({
      id: 'act:sidebar',
      group: 'Actions',
      label: 'Collapse or expand the sidebar',
      icon: 'sidebar',
      onSelect: h.toggleSidebar,
    })
  if (ctx.repo)
    actions.push({
      id: 'act:pin',
      group: 'Actions',
      label: ctx.pinned ? `Unpin ${ctx.repo}` : `Pin ${ctx.repo}`,
      icon: 'star',
      onSelect: () => h.togglePin(ctx.repo),
    })
  if (ctx.hasAnalysis)
    actions.push({
      id: 'act:copy',
      group: 'Actions',
      label: 'Copy analysis for AI',
      detail: 'This run',
      icon: 'copy',
      onSelect: h.copyAnalysis,
    })
  return [...pages, ...repos, ...actions]
}

export const searchItems = (
  items: PaletteItem[],
  query: string,
  ctx: PaletteContext,
  h: PaletteHandlers,
): PaletteItem[] => {
  const q = query.trim()
  const ranked = items
    .flatMap((item) => {
      const score = rank(q, item.label, item.detail)
      return score === null ? [] : [{ item, score }]
    })
    .toSorted((a, b) => a.score - b.score)
    .map((r) => r.item)
  const n = numericTarget(q)
  if (n === null || !ctx.repo) return ranked.slice(0, LIMIT)
  const jump: PaletteItem[] = [
    {
      id: `jump:run:${n}`,
      group: 'Jump to',
      label: `Run #${n}`,
      detail: ctx.repo,
      icon: 'workflow',
      onSelect: () => h.go(href({ name: 'run', repo: ctx.repo, id: n, attempt: 0 })),
    },
    {
      id: `jump:pr:${n}`,
      group: 'Jump to',
      label: `Pull request #${n}`,
      detail: ctx.repo,
      icon: 'pr',
      onSelect: () => h.go(href({ name: 'pr', repo: ctx.repo, number: n })),
    },
  ]
  return [...jump, ...ranked].slice(0, LIMIT)
}
