import { useCallback, useMemo, useRef, useState, type ReactNode } from 'react'
import { useAnswers } from '../api/answers'
import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { go } from '../app/navigate'
import { useOnlyRepo } from '../app/pageFilters'
import { useOpenLists, useRefreshTimer, useKeepTrying } from '../app/refresh'
import { href, showsFollowed, useRouteFact } from '../app/route'
import { setDrawer, setHelp, setPalette, toggleSidebar } from '../app/uiSlice'
import { FirstReadScope, IdleScope, isConnectionProblem } from '../features/fleet/firstRead'
import { useFirstRead } from '../features/fleet/useFirstRead'
import { FollowLayer } from '../features/follow/FollowLayer'
import { useActiveOrg } from '../features/workspace/org'
import { usePreferencesSync } from '../features/workspace/sync'
import { Drawer, OrgScope, PageHold, PageTop, ToastCorner, useFold } from '../ui'
import { AssistantLayer } from '../features/assistant/AssistantLayer'
import { assistantIsOpen, openAssistant } from '../features/assistant/panel'
import { ContextLayer } from '../features/context/ContextLayer'
import { HelpLayer } from '../features/help/HelpLayer'
import { SetupLayer } from '../features/onboarding/SetupLayer'
import { SearchLayer } from '../features/search/SearchLayer'
import { ConnectionBanner } from './ConnectionBanner'
import { FirstReadPanel, RefusalNotice } from './FirstReadPanel'
import { HaltNotice } from './HaltNotice'
import { navModeOf } from './layout'
import { navRoute } from './nav'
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
import { VersionNotice } from './VersionNotice'
import './shell.css'
import './workspace.css'

const stay = (): void => {}

/** The frame around every page. It reads of the address only what changes the frame itself; the page follows the address by itself. */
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
  const nav = navModeOf(viewport, collapsed)
  const box = useRef<HTMLDivElement>(null)
  useFold(box, nav)
  const org = useActiveOrg()
  const { pages, refusals, idle } = useFirstRead(useOnlyRepo())
  useKeepTrying(isConnectionProblem(refusals))
  const followed = useRouteFact(showsFollowed)
  const hold = useMemo(
    () => (followed && pages?.blank ? <FirstReadPanel read={pages} /> : null),
    [followed, pages],
  )

  useRefreshTimer()
  useOpenLists()
  useAnswers()
  useInputModality()
  useOverflowGuard()
  useScrollbarSize()
  usePreferencesSync()

  const onAction = useCallback(
    (a: ShortcutAction) => {
      if (assistantIsOpen() && a !== 'palette') return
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

  const closeDrawer = useCallback(() => {
    dispatch(setDrawer(false))
  }, [dispatch])
  const fold = useMemo(
    () =>
      viewport === 'wide' ? { open: nav === 'expanded', onToggle: () => dispatch(toggleSidebar()) } : null,
    [viewport, nav, dispatch],
  )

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
            <Sidebar expanded={nav === 'expanded'} fold={fold} onNavigate={stay} />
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
              <PageHold value={hold}>
                <FirstReadScope value={followed ? pages : null}>
                  <IdleScope value={idle}>{children}</IdleScope>
                </FirstReadScope>
              </PageHold>
            </PageTop>
            <span id="content-floor" className="shell-floor" aria-hidden="true" />
          </div>
          <PageScrollbar of={content} />
        </div>
        <SearchLayer />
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
