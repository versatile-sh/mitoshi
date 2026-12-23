import { href, type Route } from '../app/route'
import { nameOf, ownerOf } from '../lib/repo'
import type { Run } from '../model/types'
import type { IconName } from '../ui'
import { settingsSectionInfos } from '../features/settings/tabs'
import { navPage, navPageOf } from './nav'

/** The state of a run, drawn in place of the icon of its crumb. */
export type CrumbState = Pick<Run, 'status' | 'conclusion'>

/** One place in the path; `short` stands for the label on a phone when the page has its whole name under the bar. */
export type Crumb = {
  key: string
  label: string
  short?: string
  icon: IconName
  href?: string
  owner?: string
  state?: CrumbState
}

export type CrumbContext = {
  runName?: string | undefined
  runState?: CrumbState | undefined
  prTitle?: string | undefined
}

const repoCrumb = (repo: string): Crumb => {
  const crumb: Crumb = {
    key: 'repo',
    label: nameOf(repo),
    icon: 'repo',
    href: href({ name: 'repo', repo, tab: 'overview' }),
  }
  return repo.includes('/') ? { ...crumb, owner: `${ownerOf(repo)}/` } : crumb
}

const pageCrumb = (route: Route): Crumb => {
  const item = navPageOf(route)
  return { key: 'page', label: item?.label ?? 'Home', icon: item?.icon ?? 'home' }
}

const reposCrumb = (): Crumb => ({
  key: 'repos',
  label: navPage('repos')?.label ?? 'Repositories',
  icon: 'repo',
  href: href({ name: 'repos' }),
})

const buildCrumbs = (route: Route, ctx: CrumbContext): Crumb[] => {
  switch (route.name) {
    case 'repo':
      return [reposCrumb(), repoCrumb(route.repo)]
    case 'run': {
      const run: Crumb = {
        key: 'run',
        label: ctx.runName ?? 'Run',
        short: 'Run',
        icon: 'workflow',
        ...(ctx.runState ? { state: ctx.runState } : {}),
      }
      if (route.tests?.replay) {
        const { repo, id, attempt } = route
        return [
          repoCrumb(repo),
          { ...run, href: href({ name: 'run', repo, id, attempt }) },
          { key: 'replay', label: 'Replay', icon: 'play' },
        ]
      }
      return [repoCrumb(route.repo), run]
    }
    case 'pr':
      return [
        repoCrumb(route.repo),
        {
          key: 'prs',
          label: 'Pull requests',
          icon: 'pr',
          href: href({ name: 'repo', repo: route.repo, tab: 'prs' }),
        },
        {
          key: 'pr',
          label: ctx.prTitle ? `#${route.number} ${ctx.prTitle}` : `#${route.number}`,
          short: `#${route.number}`,
          icon: 'pr',
        },
      ]
    case 'queue':
    case 'trends':
    case 'delivery':
    case 'tuning':
      return [...(route.only ? [repoCrumb(route.only)] : []), pageCrumb(route)]
    case 'runs':
    case 'flaky':
    case 'profile':
    case 'interface':
    case 'prs':
      return [...(route.repo ? [repoCrumb(route.repo)] : []), pageCrumb(route)]
    case 'e2e': {
      const page = pageCrumb(route)
      const scope = route.repo ? [repoCrumb(route.repo)] : []
      return route.repo && route.test
        ? [
            ...scope,
            { ...page, href: href({ name: 'e2e', repo: route.repo, tab: 'tests' }) },
            { key: 'test', label: 'History', icon: 'clock' },
          ]
        : [...scope, page]
    }
    case 'settings': {
      const item = navPage('settings')
      const section = settingsSectionInfos.find((p) => p.value === route.tab)
      const page: Crumb = { key: 'page', label: item?.label ?? 'Settings', icon: item?.icon ?? 'sliders' }
      return section
        ? [
            { ...page, href: href({ name: 'settings' }) },
            { key: 'tab', label: section.label, icon: section.icon },
          ]
        : [page]
    }
    case 'notfound':
      return [{ key: 'page', label: 'Page not found', icon: 'alert' }]
    default:
      return [pageCrumb(route)]
  }
}

const withoutSelfLink = (crumbs: Crumb[], route: Route): Crumb[] => {
  const here = href(route)
  return crumbs.map(({ href: to, ...rest }) =>
    to === undefined || to === here ? rest : { ...rest, href: to },
  )
}

/** What a screen reader hears when the page changes: its most specific crumb first, then the ones above it. */
export const pageName = (crumbs: readonly Crumb[]): string =>
  crumbs
    .map((c) => c.label)
    .toReversed()
    .join(' · ')

/** The breadcrumbs of a route; a crumb that would link to the page already open carries no link. */
export const crumbsOf = (route: Route, ctx: CrumbContext): Crumb[] =>
  withoutSelfLink(buildCrumbs(route, ctx), route)
