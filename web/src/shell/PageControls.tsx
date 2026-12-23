import { useMemo, type ReactNode } from 'react'
import { go } from '../app/navigate'
import { href, scopeRepoOf, useRoute, type Route } from '../app/route'
import { PageTools, PageViews, Segmented } from '../ui'
import { navSwitchOf } from './nav'
import { VariablesBar, variablesFor } from './VariablesBar'

const switchBeside = (route: Route) => {
  const s = navSwitchOf(route)
  if (!s) return null
  return {
    title: s.title,
    switcher: (
      <Segmented
        label={`${s.title}: view`}
        value={s.value}
        options={s.views}
        onChange={(v) => {
          const next = s.views.find((o) => o.value === v)
          if (next) go(href(next.route))
        }}
      />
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
