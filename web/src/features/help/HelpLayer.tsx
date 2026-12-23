import { Suspense, useEffect, useState } from 'react'
import { whenIdle } from '../../lib/idle'
import { part } from '../../lib/part'
import { Boundary, Drawer } from '../../ui'
import { closeHelp, useHelp } from './helpStore'
import { stopTour, useTour } from './tour'

const HelpDrawer = part(
  () => import('./HelpDrawer'),
  (m) => m.HelpDrawer,
)
const TourHost = part(
  () => import('./TourHost'),
  (m) => m.TourHost,
)

/** Mounts the help drawer and the tour once, at the shell; the drawer mounts closed while the browser is idle. Code that cannot be loaded closes them again. */
export const HelpLayer = () => {
  const { open } = useHelp()
  const tour = useTour()
  const [drawerSeen, setDrawerSeen] = useState(false)
  if (open && !drawerSeen) setDrawerSeen(true)
  useEffect(
    () =>
      whenIdle(() => {
        Drawer.preload()
        void HelpDrawer.warm().then(
          () => setDrawerSeen(true),
          () => undefined,
        )
      }),
    [],
  )
  return (
    <>
      <Boundary fallback={null} resetKey={open} onError={closeHelp}>
        <Suspense fallback={null}>{drawerSeen ? <HelpDrawer /> : null}</Suspense>
      </Boundary>
      <Boundary fallback={null} resetKey={tour !== null} onError={stopTour}>
        <Suspense fallback={null}>{tour ? <TourHost /> : null}</Suspense>
      </Boundary>
    </>
  )
}
