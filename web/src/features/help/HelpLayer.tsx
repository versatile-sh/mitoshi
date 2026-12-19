import { lazy, Suspense, useEffect, useState } from 'react'
import { Drawer } from '../../ui'
import { useHelp } from './helpStore'
import { useTour } from './tour'

const loadDrawer = () => import('./HelpDrawer')
const HelpDrawer = lazy(() => loadDrawer().then((m) => ({ default: m.HelpDrawer })))
const TourHost = lazy(() => import('./TourHost').then((m) => ({ default: m.TourHost })))

const whenIdle = (run: () => void): (() => void) => {
  if (typeof window.requestIdleCallback === 'function') {
    const id = window.requestIdleCallback(run, { timeout: 4000 })
    return () => window.cancelIdleCallback(id)
  }
  const id = window.setTimeout(run, 1500)
  return () => window.clearTimeout(id)
}

/** Mounts the help drawer and the tour once, at the shell; the drawer mounts closed while the browser is idle. */
export const HelpLayer = () => {
  const { open } = useHelp()
  const tour = useTour()
  const [drawerSeen, setDrawerSeen] = useState(false)
  if (open && !drawerSeen) setDrawerSeen(true)
  useEffect(
    () =>
      whenIdle(() => {
        Drawer.preload()
        void loadDrawer().then(() => setDrawerSeen(true))
      }),
    [],
  )
  return (
    <Suspense fallback={null}>
      {drawerSeen ? <HelpDrawer /> : null}
      {tour ? <TourHost /> : null}
    </Suspense>
  )
}
