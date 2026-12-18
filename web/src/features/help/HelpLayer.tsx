import { lazy, Suspense, useState } from 'react'
import { useHelp } from './helpStore'
import { useTour } from './tour'

const HelpDrawer = lazy(() => import('./HelpDrawer').then((m) => ({ default: m.HelpDrawer })))
const TourHost = lazy(() => import('./TourHost').then((m) => ({ default: m.TourHost })))

/** Mounts the help drawer and the tour once, at the shell; their code loads the first time they are used. */
export const HelpLayer = () => {
  const { open } = useHelp()
  const tour = useTour()
  const [drawerSeen, setDrawerSeen] = useState(false)
  if (open && !drawerSeen) setDrawerSeen(true)
  return (
    <Suspense fallback={null}>
      {drawerSeen ? <HelpDrawer /> : null}
      {tour ? <TourHost /> : null}
    </Suspense>
  )
}
