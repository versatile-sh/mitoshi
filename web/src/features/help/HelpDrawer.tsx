import { useRef, type KeyboardEvent } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { useRouteFact } from '../../app/route'
import { setHelp } from '../../app/uiSlice'
import {
  Button,
  Drawer,
  DrawerHead,
  ErrorState,
  SearchField,
  SectionTabs,
  Skeleton,
  tabIds,
  usesFinger,
  type TabItem,
} from '../../ui'
import { openSetup } from '../onboarding/setupState'
import { readLibraryAhead } from './api'
import { GLOSSARY } from './glossary'
import { GuideLink } from './GuideLink'
import { GuideBar, GuideView } from './GuideView'
import { guideFor } from './guides'
import { helpId, partsOfPage } from './helpIndex'
import { HelpResults } from './HelpResults'
import {
  closeHelp,
  findHelp,
  readHelp,
  setHelpGuide,
  setHelpView,
  showInHelp,
  useHelp,
  type HelpView,
} from './helpStore'
import { helpKeyOf, PAGE_HELP, type HelpKey, type TourId } from './pageHelp'
import { startTour } from './tour'
import { useHelpSearch } from './useHelpSearch'
import { focusOfText, useShownPlace } from './useShownPlace'
import './help.css'

const BASE = 'help'

const views: TabItem<HelpView>[] = [
  { value: 'page', label: 'This page' },
  { value: 'glossary', label: 'Glossary' },
  { value: 'guide', label: 'Guide' },
]

/** The pages in front of the portal, which has the setup guide and the keys. */
const isInFront = (page: HelpKey): boolean => page === 'setup' || page === 'login'

const startSetup = (): void => {
  closeHelp()
  openSetup()
}

const takeTour = (id: TourId): void => {
  closeHelp()
  requestAnimationFrame(() => startTour(id))
}

const PageView = ({ route, anchor }: { route: HelpKey; anchor: string | null }) => {
  const help = PAGE_HELP[route]
  const { tour } = help
  const { guide, at, about } = guideFor(route)
  const top = useShownPlace<HTMLDivElement>(anchor)
  const [, ...parts] = partsOfPage(help)
  return (
    <div className="help-page" ref={top}>
      <div className="help-title">
        <h3 id={helpId(help.title)} className="help-h">
          {help.title}
        </h3>
        {tour ? (
          <Button icon="flag" onClick={() => takeTour(tour)}>
            Page tour
          </Button>
        ) : null}
      </div>
      <p className="help-lead">{help.summary}</p>
      <dl className="help-panels">
        {parts.map(({ name, text }) => (
          <div key={name} id={helpId(name)} className="help-panel">
            <dt>{name}</dt>
            <dd>{text}</dd>
          </div>
        ))}
      </dl>
      <p className="help-more">
        <GuideLink slug={guide} at={at ?? null} className="md-link" onGuide={setHelpGuide}>
          Read about {about} in the guide
        </GuideLink>
      </p>
    </div>
  )
}

const GlossaryView = ({ anchor }: { anchor: string | null }) => {
  const top = useShownPlace<HTMLDListElement>(anchor)
  return (
    <dl className="help-glossary" ref={top}>
      {GLOSSARY.map((t) => (
        <div key={t.term} id={helpId(t.term)} className="help-term">
          <dt>
            {t.term}
            {t.also ? <span className="help-also"> also called {t.also}</span> : null}
          </dt>
          <dd>{t.meaning}</dd>
        </div>
      ))}
    </dl>
  )
}

const Content = () => {
  const help = useHelp()
  const dispatch = useAppDispatch()
  const route = useRouteFact(helpKeyOf)
  const page = PAGE_HELP[route]
  const { query, found, guides } = useHelpSearch(help.find, page)
  const field = useRef<HTMLInputElement>(null)
  const panel = useRef<HTMLDivElement>(null)
  const ids = tabIds(BASE, help.view)
  const here = guideFor(route)
  const slug = help.guide ?? here.guide
  const isAsked = help.find.trim() !== ''

  const openShortcuts = () => {
    closeHelp()
    dispatch(setHelp(true))
  }

  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.nativeEvent.isComposing || !(e.target instanceof HTMLElement)) return
    const hits = [...(panel.current?.querySelectorAll<HTMLElement>('.help-hit') ?? [])]
    const at = hits.indexOf(e.target)
    const inField = e.target === field.current
    if (!inField && at === -1) return
    const act = (() => {
      switch (e.key) {
        case 'Escape':
          return isAsked
            ? () => {
                findHelp('')
                field.current?.focus()
              }
            : null
        case 'ArrowDown':
          return () => hits[at + 1]?.focus()
        case 'ArrowUp':
          return inField ? null : () => (hits[at - 1] ?? field.current)?.focus()
        case 'Enter':
          if (!inField || !isAsked) return null
          return () => (help.view === 'results' ? hits[0]?.click() : setHelpView('results'))
        default:
          return null
      }
    })()
    if (!act) return
    e.preventDefault()
    e.stopPropagation()
    act()
  }

  return (
    <div
      className="drawer-frame help"
      data-asked={isAsked ? '' : undefined}
      onKeyDown={onKey}
      onFocus={(e) => {
        if (e.target === field.current) readLibraryAhead(dispatch)
      }}
    >
      <DrawerHead
        title="Help"
        closeLabel="Close help"
        onClose={closeHelp}
        actions={
          <SearchField
            label="Find in help"
            placeholder="Find in help"
            value={help.find}
            onChange={findHelp}
            inputRef={field}
          />
        }
      />
      <SectionTabs
        label="Help sections"
        base={BASE}
        value={help.view}
        sections={
          isAsked ? [...views, { value: 'results', label: 'Results', count: found.entries.length }] : views
        }
        onChange={setHelpView}
        short
        tools={
          isInFront(route) ? null : (
            <>
              <Button icon="list" onClick={startSetup}>
                Setup guide
              </Button>
              <Button icon="keyboard" className="help-keys" onClick={openShortcuts}>
                Shortcuts
              </Button>
            </>
          )
        }
      />
      {help.view === 'guide' ? <GuideBar slug={slug} onOpen={setHelpGuide} /> : null}
      <div
        role="tabpanel"
        id={ids.panel}
        aria-labelledby={ids.tab}
        className="drawer-body"
        tabIndex={0}
        ref={panel}
      >
        {help.view === 'page' ? <PageView route={route} anchor={help.anchor} /> : null}
        {help.view === 'glossary' ? <GlossaryView anchor={help.anchor} /> : null}
        {help.view === 'guide' ? (
          <GuideView
            key={slug}
            slug={slug}
            anchor={help.guide ? help.anchor : (here.at ?? null)}
            onOpen={setHelpGuide}
          />
        ) : null}
        {help.view === 'results' ? (
          <HelpResults
            find={help.find}
            query={query}
            found={found}
            onOpen={(to) => {
              showInHelp(to)
              panel.current?.focus({ preventScroll: true })
            }}
            rest={
              guides.isError ? (
                <ErrorState error={guides.error} onRetry={() => void guides.refetch()} />
              ) : guides.data === undefined ? (
                <Skeleton lines={6} />
              ) : null
            }
          />
        ) : null}
      </div>
    </div>
  )
}

/** The field when Help opens to be asked, the text when it opens at a place, so that the keys that scroll work at once. With a finger never the field: its keyboard would cover half of it. */
const firstFocus = (): HTMLElement | null =>
  usesFinger() || readHelp().view === 'guide'
    ? focusOfText()
    : document.querySelector<HTMLElement>('.help .search-field input')

/** Help: the page on screen explained, the glossary, the guides, and one search over all three. */
export const HelpDrawer = () => {
  const { open, side } = useHelp()
  return (
    <Drawer
      open={open}
      warm
      onClose={closeHelp}
      label="Help"
      side={side}
      className="help-drawer"
      initialFocus={firstFocus}
    >
      <Content />
    </Drawer>
  )
}
