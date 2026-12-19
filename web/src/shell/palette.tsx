import type { ReactNode } from 'react'
import { href } from '../app/route'
import { ranges, rangeLabel, type Range } from '../app/range'
import { orgLabel, sameOrg } from '../lib/workspace'
import { settingsSectionInfos } from '../features/settings/tabs'
import { Icon, type PaletteItem } from '../ui'
import { allNavItems, navRoute } from './nav'

export type PaletteContext = {
  repos: string[]
  favourites: string[]
  reposOnly: boolean
  repoMark?: (repo: string) => ReactNode
  repo: string
  orgs: string[]
  org: string
  isAdmin: boolean
  dark: boolean
  favourite: boolean
  hasAnalysis: boolean
  collapsible: boolean
  ai: boolean
}

export type PaletteHandlers = {
  go: (hash: string) => void
  toggleTheme: () => void
  toggleFavourite: (repo: string) => void
  switchOrg: (org: string) => void
  toggleSidebar: () => void
  copyAnalysis: () => void
  showHelp: () => void
  askAssistant: () => void
  refresh: () => void
  setRange: (r: Range) => void
}

export const LIMIT = 40

const FAVOURITES = 'Favourites'
const REPOSITORIES = 'Repositories'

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
  const pages: PaletteItem[] = [
    ...allNavItems.map((i) => ({
      id: `page:${i.id}`,
      group: 'Pages',
      label: i.label,
      detail: i.description,
      icon: i.icon,
      onSelect: () => h.go(href(navRoute(i.id, ctx.repo))),
    })),
    ...settingsSectionInfos
      .filter((p) => !p.admin || ctx.isAdmin)
      .map((p) => ({
        id: `page:${p.value}`,
        group: 'Pages',
        label: p.label,
        detail: p.description,
        icon: p.icon,
        onSelect: () => h.go(href({ name: 'settings', tab: p.value })),
      })),
  ]
  const starred = new Set(ctx.favourites.map((r) => r.toLowerCase()))
  const repos: PaletteItem[] = ctx.repos.flatMap((r) => {
    const favourite = starred.has(r.toLowerCase())
    const open: PaletteItem = {
      id: `repo:${r}`,
      group: favourite ? FAVOURITES : REPOSITORIES,
      label: r,
      detail: 'Overview',
      icon: 'repo',
      ...(ctx.repoMark ? { mark: ctx.repoMark(r) } : {}),
      ...(favourite ? { trailing: <Icon name="star" className="fav-mark" label="Favourite" /> } : {}),
      onSelect: () => h.go(href({ name: 'repo', repo: r, tab: 'overview' })),
    }
    if (ctx.reposOnly) return [open]
    return [
      open,
      {
        id: `prs:${r}`,
        group: 'Pull requests',
        label: `${r} pull requests`,
        detail: 'Pull requests',
        icon: 'pr' as const,
        onSelect: () => h.go(href({ name: 'prs', repo: r })),
      },
    ]
  })
  const actions: PaletteItem[] = [
    {
      id: 'act:theme',
      group: 'Actions',
      label: ctx.dark ? 'Switch to light theme' : 'Switch to dark theme',
      icon: ctx.dark ? 'sun' : 'moon',
      onSelect: h.toggleTheme,
    },
    ...ctx.orgs
      .filter((o) => !sameOrg(o, ctx.org))
      .map((o) => ({
        id: `org:${o}`,
        group: 'Actions',
        label: `Switch to ${orgLabel(o)}`,
        detail: 'Organization',
        icon: 'org' as const,
        onSelect: () => h.switchOrg(o),
      })),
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
  if (ctx.ai)
    actions.unshift({
      id: 'act:ask',
      group: 'Actions',
      label: 'Ask Mitoshi',
      detail: 'a',
      icon: 'spark',
      onSelect: h.askAssistant,
    })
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
      id: 'act:favourite',
      group: 'Actions',
      label: ctx.favourite ? `Remove ${ctx.repo} from favourites` : `Add ${ctx.repo} to favourites`,
      icon: 'star',
      onSelect: () => h.toggleFavourite(ctx.repo),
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
  return ctx.reposOnly ? repos : [...pages, ...repos, ...actions]
}

const isRepo = (i: PaletteItem): boolean => i.id.startsWith('repo:')

/** Keeps every slot a repository held, but puts the favourites in the first ones. */
const favouritesFirst = (ranked: PaletteItem[]): PaletteItem[] => {
  const repos = ranked.filter(isRepo)
  const sorted = [
    ...repos.filter((i) => i.group === FAVOURITES),
    ...repos.filter((i) => i.group !== FAVOURITES),
  ]
  let at = 0
  return ranked.map((i) => (isRepo(i) ? (sorted[at++] ?? i) : i))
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
  const ordered = favouritesFirst(ranked)
  const n = numericTarget(q)
  if (n === null || !ctx.repo) return ordered.slice(0, LIMIT)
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
  return [...jump, ...ordered].slice(0, LIMIT)
}
