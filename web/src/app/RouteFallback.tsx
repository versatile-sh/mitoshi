import { crumbsOf } from '../shell/crumbs'
import { nameOf } from '../lib/repo'
import { Page } from '../ui/Page'
import { PanelSkeleton } from '../ui/Skeleton'
import type { Route } from './route'

/** The title a page opens with, read from its address before the code of the page is there to say it. */
export const openingTitle = (route: Route): string => {
  const crumbs = crumbsOf(route, { workspace: '' })
  switch (route.name) {
    case 'repo':
      return nameOf(route.repo)
    case 'runs':
    case 'prs':
      if (route.repo) return nameOf(route.repo)
      break
    case 'pr':
      return `Pull request #${route.number}`
  }
  return (crumbs.find((c) => c.key === 'page') ?? crumbs.at(-1))?.label ?? ''
}

/** What stands in for a page until its code arrives: the title it will have and the place of its first panel. */
export const RouteFallback = ({ route }: { route: Route }) => (
  <Page title={openingTitle(route)} className="is-opening">
    <PanelSkeleton />
  </Page>
)
