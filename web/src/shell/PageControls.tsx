import { useMemo, type ReactNode } from 'react'
import { go } from '../app/navigate'
import { variablesFor } from '../app/pageFilters'
import { href, scopeRepoOf, useRoute, type Route } from '../app/route'
import { PageTools, PageViews, Segmented, Tabs } from '../ui'
import { navSwitchOf, type NavViewId } from './nav'
import { VariablesBar } from './VariablesBar'

const SWITCH_ROOM = 4

const switchBeside = (route: Route) => {
  const s = navSwitchOf(route)
  if (!s) return null
  const label = `${s.title}: view`
  const open = (v: NavViewId): void => {
    const next = s.views.find((o) => o.value === v)
    if (next) go(href(next.route))
  }
  return {
    title: s.title,
    switcher:
      s.views.length > SWITCH_ROOM ? (
        <Tabs label={label} base={s.id} value={s.value} tabs={s.views} onChange={open} />
      ) : (
        <Segmented label={label} value={s.value} options={s.views} onChange={open} />
      ),
  }
}

/** What the frame lends to the page on screen: the filters it answers to and the switch between the pages of its menu entry. */
export const PageControls = ({ children }: { children: ReactNode }) => {
  const route = useRoute()
  const keys = variablesFor(route)
  const repo = scopeRepoOf(route)
  const tools = useMemo(
    () => (keys.length > 0 ? <VariablesBar keys={keys} {...(repo ? { repo } : {})} /> : null),
    [keys, repo],
  )
  const views = useMemo(() => switchBeside(route), [route])
  return (
    <PageTools value={tools}>
      <PageViews value={views}>{children}</PageViews>
    </PageTools>
  )
}
