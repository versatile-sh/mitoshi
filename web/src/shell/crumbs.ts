import { href, type Route } from '../app/route'
import type { IconName } from '../ui'
import { repoTabIcon, repoTabLabel } from '../features/scope/tabs'
import { navItem, navIdOf } from './nav'

export type Crumb = { key: string; label: string; icon: IconName; href?: string; owner?: string }

export type CrumbContext = { workspace: string; jobName?: string | undefined }

const repoCrumb = (repo: string): Crumb => {
  const at = repo.indexOf('/')
  const crumb: Crumb = {
    key: 'repo',
    label: at === -1 ? repo : repo.slice(at + 1),
    icon: 'repo',
    href: href({ name: 'repo', repo, tab: 'overview' }),
  }
  return at === -1 ? crumb : { ...crumb, owner: repo.slice(0, at + 1) }
}

const FLEET_ROUTES: ReadonlySet<Route['name']> = new Set(['overview', 'repos', 'repo', 'run', 'pr', 'local'])

export const crumbsOf = (route: Route, ctx: CrumbContext): Crumb[] => {
  const ws: Crumb = {
    key: 'ws',
    label: FLEET_ROUTES.has(route.name) ? 'Fleet' : ctx.workspace,
    icon: 'org',
    href: href({ name: 'overview' }),
  }
  switch (route.name) {
    case 'repo':
      return [
        ws,
        repoCrumb(route.repo),
        { key: 'tab', label: repoTabLabel[route.tab], icon: repoTabIcon[route.tab] },
      ]
    case 'run': {
      const run: Crumb = { key: 'run', label: `Run #${route.id}`, icon: 'workflow' }
      const job: Crumb[] = ctx.jobName ? [{ key: 'job', label: ctx.jobName, icon: 'cpu' }] : []
      const linked =
        job.length > 0
          ? { ...run, href: href({ name: 'run', repo: route.repo, id: route.id, attempt: route.attempt }) }
          : run
      return [ws, repoCrumb(route.repo), linked, ...job]
    }
    case 'pr':
      return [
        ws,
        repoCrumb(route.repo),
        {
          key: 'prs',
          label: 'Pull requests',
          icon: 'pr',
          href: href({ name: 'repo', repo: route.repo, tab: 'prs' }),
        },
        { key: 'pr', label: `#${route.number}`, icon: 'pr' },
      ]
    case 'runs':
    case 'prs': {
      const item = navItem(navIdOf(route))
      return [
        ws,
        ...(route.repo ? [repoCrumb(route.repo)] : []),
        { key: 'page', label: item?.label ?? route.name, icon: item?.icon ?? 'list' },
      ]
    }
    default: {
      const item = navItem(navIdOf(route))
      return [ws, { key: 'page', label: item?.label ?? 'Home', icon: item?.icon ?? 'home' }]
    }
  }
}
