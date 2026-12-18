import { useEffect, useRef } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { parseRoute, useHash } from '../../app/route'
import { setHelp } from '../../app/uiSlice'
import { Button, Tabs, tabIds, type TabItem } from '../../ui'
import { showSetupGuide } from '../onboarding/setupState'
import { GLOSSARY } from './glossary'
import { GuideView } from './GuideView'
import { guideForRoute } from './guides'
import { closeHelp, setHelpGuide, setHelpView, useHelp, type HelpView } from './helpStore'
import { helpKeyOf, PAGE_HELP, type HelpKey } from './pageHelp'
import { startTour } from './tour'
import './help.css'

const BASE = 'help'

const tabs: TabItem<HelpView>[] = [
  { value: 'page', label: 'This page' },
  { value: 'glossary', label: 'Glossary' },
  { value: 'guide', label: 'Guide' },
]

const PageView = ({ route }: { route: HelpKey }) => {
  const help = PAGE_HELP[route]
  return (
    <div className="help-page">
      <h3 className="help-h">{help.title}</h3>
      <p className="help-lead">{help.summary}</p>
      <dl className="help-panels">
        {help.panels.map((p) => (
          <div key={p.name} className="help-panel">
            <dt>{p.name}</dt>
            <dd>{p.text}</dd>
          </div>
        ))}
      </dl>
      {help.reading ? (
        <section className="help-reading" aria-label="How to read it">
          <h4 className="help-h">How to read it</h4>
          <p>{help.reading}</p>
        </section>
      ) : null}
      <Button variant="ghost" icon="book" onClick={() => setHelpGuide(guideForRoute(route))}>
        Read the guide for this page
      </Button>
    </div>
  )
}

const GlossaryView = () => (
  <dl className="help-glossary">
    {GLOSSARY.map((t) => (
      <div key={t.term} className="help-term">
        <dt>{t.term}</dt>
        <dd>{t.meaning}</dd>
      </div>
    ))}
  </dl>
)

const openSetup = (): void => {
  closeHelp()
  showSetupGuide()
}

const Content = () => {
  const help = useHelp()
  const dispatch = useAppDispatch()
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = helpKeyOf(parseRoute(useHash(), remembered))
  const page = PAGE_HELP[route]
  const ids = tabIds(BASE, help.view)

  const openShortcuts = () => {
    closeHelp()
    dispatch(setHelp(true))
  }
  const takeTour = () => {
    const id = page.tour
    closeHelp()
    if (id) requestAnimationFrame(() => startTour(id))
  }

  return (
    <div className="help">
      <header className="help-head">
        <h2 className="help-title">Help</h2>
        <Button variant="ghost" icon="x" aria-label="Close help" onClick={closeHelp} />
      </header>
      <div className="help-actions">
        <Button icon="list" onClick={openSetup}>
          Setup guide
        </Button>
        <Button icon="flag" disabled={!page.tour} onClick={takeTour}>
          Page tour
        </Button>
        <Button icon="keyboard" onClick={openShortcuts}>
          Shortcuts
        </Button>
      </div>
      {page.tour ? null : <p className="help-hint">Tours cover Home and a run page.</p>}
      <Tabs label="Help sections" base={BASE} value={help.view} tabs={tabs} onChange={setHelpView} />
      <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="help-body">
        {help.view === 'page' ? <PageView route={route} /> : null}
        {help.view === 'glossary' ? <GlossaryView /> : null}
        {help.view === 'guide' ? (
          <GuideView
            key={help.guide ?? guideForRoute(route)}
            slug={help.guide ?? guideForRoute(route)}
            anchor={help.anchor}
            onOpen={(slug, anchor) => setHelpGuide(slug, anchor)}
          />
        ) : null}
      </div>
    </div>
  )
}

/** Right drawer with the current page explained, the glossary and the bundled guides. */
export const HelpDrawer = () => {
  const { open } = useHelp()
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (open && !d.open) d.showModal()
    if (!open && d.open) d.close()
  }, [open])
  return (
    <dialog
      ref={ref}
      className="drawer help-drawer"
      aria-label="Help"
      onClose={closeHelp}
      onClick={(e) => {
        if (e.target === e.currentTarget) closeHelp()
      }}
    >
      {open ? <Content /> : null}
    </dialog>
  )
}
