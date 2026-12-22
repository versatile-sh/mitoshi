import { lazy, Suspense, useState } from 'react'
import { useSetupOpen } from './setupState'

const SetupDrawer = lazy(() => import('./SetupDrawer').then((m) => ({ default: m.SetupDrawer })))

/** Mounts the setup guide once, at the shell; its code loads the first time it opens. */
export const SetupLayer = () => {
  const open = useSetupOpen()
  const [seen, setSeen] = useState(open)
  if (open && !seen) setSeen(true)
  return seen ? (
    <Suspense fallback={null}>
      <SetupDrawer open={open} />
    </Suspense>
  ) : null
}
