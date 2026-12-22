import { useCallback, useMemo, useRef, useState, type ReactNode } from 'react'
import { useAnswers } from '../api/answers'
import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector, useCurrentRoute } from '../app/hooks'
import { go } from '../app/navigate'
import { useRefreshTimer } from '../app/refresh'
import { href, repoOf, scopeRepoOf, showsFollowed, type Route } from '../app/route'
import { setDrawer, setHelp, setPalette, toggleSidebar } from '../app/uiSlice'
import { FirstReadScope } from '../features/fleet/firstRead'
import { useFirstRead } from '../features/fleet/useFirstRead'
import { FollowLayer } from '../features/follow/FollowLayer'
import { useActiveOrg } from '../features/workspace/org'
import { usePreferencesSync } from '../features/workspace/sync'
import {
  Drawer,
  OrgScope,
  PageHold,
  PageTools,
  PageTop,
  PageViews,
  Segmented,
  ToastCorner,
  useFold,
} from '../ui'
import { AssistantLayer } from '../features/assistant/AssistantLayer'
import { openAssistant } from '../features/assistant/panel'
import { ContextLayer } from '../features/context/ContextLayer'
import { HelpLayer } from '../features/help/HelpLayer'
import { SetupLayer } from '../features/onboarding/SetupLayer'
import { CommandPalette } from './CommandPalette'
import { ConnectionBanner } from './ConnectionBanner'
import { FirstReadPanel, RefusalNotice } from './FirstReadPanel'
import { HaltNotice } from './HaltNotice'
import { navModeOf } from './layout'
import { navRoute, navSwitchOf } from './nav'
import { PageScrollbar } from './PageScrollbar'
import { sessionOf } from './session'
import { ShellTop } from './ShellTop'
import { ShortcutsSheet } from './ShortcutsSheet'
import { Sidebar } from './Sidebar'
import { useShortcuts, type ShortcutAction } from './shortcuts'
import { useInputModality } from './useInputModality'
import { useOverflowGuard } from './useOverflowGuard'
import { useScrollbarSize } from './useScrollbarSize'
import { TopBar } from './TopBar'
import { useViewport } from './useViewport'
import { VariablesBar, variablesFor } from './VariablesBar'
import { VersionNotice } from './VersionNotice'
import './shell.css'
import './workspace.css'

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

export const Shell = ({ children }: { children: ReactNode }) => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const { ai } = sessionOf(config)
  const viewport = useViewport()
  const collapsed = useAppSelector((s) => s.ui.sidebarCollapsed)
  const [top, setTop] = useState<HTMLElement | null>(null)
  const content = useRef<HTMLDivElement>(null)
  const drawerOpen = useAppSelector((s) => s.ui.drawerOpen)
  const help = useAppSelector((s) => s.ui.helpOpen)
  const route = useCurrentRoute()
  const scopedRepo = scopeRepoOf(route) ?? ''
  const variables = variablesFor(route)
  const nav = navModeOf(viewport, collapsed)
  const box = useRef<HTMLDivElement>(null)
  useFold(box, nav)
  const views = useMemo(() => switchBeside(route), [route])
  const org = useActiveOrg()
  const { pages, refusals } = useFirstRead(repoOf(route))
  const followed = showsFollowed(route)
  const hold = followed && pages?.blank ? <FirstReadPanel read={pages} /> : null

  useRefreshTimer()
  useAnswers()
  useInputModality()
  useOverflowGuard()
  useScrollbarSize()
  usePreferencesSync()

  const onAction = useCallback(
    (a: ShortcutAction) => {
      if (a === 'search' || a === 'palette') dispatch(setPalette(true))
      else if (a === 'help') dispatch(setHelp(true))
      else if (a === 'assistant') openAssistant()
      else if (a === 'sidebar') {
        if (viewport === 'wide') dispatch(toggleSidebar())
      } else go(href(navRoute(a)))
    },
    [dispatch, viewport],
  )
  useShortcuts(onAction, ai)

  const closeDrawer = () => dispatch(setDrawer(false))
  const fold =
    viewport === 'wide' ? { open: nav === 'expanded', onToggle: () => dispatch(toggleSidebar()) } : null

  return (
    <OrgScope.Provider value={org}>
      <div ref={box} className="shell" data-nav={nav}>
        <button
          type="button"
          className="skip-link"
          onClick={() => document.getElementById('content')?.focus()}
        >
          Skip to content
        </button>
        {viewport === 'narrow' ? (
          <Drawer open={drawerOpen} onClose={closeDrawer} label="Menu">
            <Sidebar expanded fold={null} onNavigate={closeDrawer} onClose={closeDrawer} />
          </Drawer>
        ) : (
          <aside className="shell-side">
            <Sidebar expanded={nav === 'expanded'} fold={fold} onNavigate={() => {}} />
          </aside>
        )}
        <div className="shell-main">
          <ShellTop>
            <TopBar menu={viewport === 'narrow'} read={pages} slot={setTop} />
            <ConnectionBanner />
            <HaltNotice />
            {hold ? null : <RefusalNotice refusals={refusals} />}
          </ShellTop>
          <div ref={content} id="content" tabIndex={-1} className="shell-content fade-end">
            <PageTop value={top}>
              <PageTools
                value={
                  variables.length > 0 ? (
                    <VariablesBar keys={variables} {...(scopedRepo ? { repo: scopedRepo } : {})} />
                  ) : null
                }
              >
                <PageViews value={views}>
                  <PageHold value={hold}>
                    <FirstReadScope value={followed ? pages : null}>{children}</FirstReadScope>
                  </PageHold>
                </PageViews>
              </PageTools>
            </PageTop>
            <span id="content-floor" className="shell-floor" aria-hidden="true" />
          </div>
          <PageScrollbar of={content} />
        </div>
        <CommandPalette />
        <ContextLayer />
        <ShortcutsSheet open={help} onClose={() => dispatch(setHelp(false))} />
        <HelpLayer />
        <SetupLayer />
        <ToastCorner>
          <VersionNotice />
          <FollowLayer />
        </ToastCorner>
        {ai ? <AssistantLayer /> : null}
      </div>
    </OrgScope.Provider>
  )
}
