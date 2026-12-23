import { Suspense, useState } from 'react'
import { part } from '../../lib/part'
import { Boundary } from '../../ui'
import { closeSetup, useSetupOpen } from './setupState'

const SetupDrawer = part(
  () => import('./SetupDrawer'),
  (m) => m.SetupDrawer,
)

/** Mounts the setup guide once, at the shell; its code loads the first time it opens. Code that cannot be loaded closes it again. */
export const SetupLayer = () => {
  const open = useSetupOpen()
  const [seen, setSeen] = useState(open)
  if (open && !seen) setSeen(true)
  return seen ? (
    <Boundary fallback={null} resetKey={open} onError={closeSetup}>
      <Suspense fallback={null}>
        <SetupDrawer open={open} />
      </Suspense>
    </Boundary>
  ) : null
}
