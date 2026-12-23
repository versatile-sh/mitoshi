import { lazy, Suspense, useEffect, useState } from 'react'
import { whenIdle } from '../../lib/idle'
import { ContextMenu } from '../../ui'

const loadHost = () => import('./ContextHost')
const ContextHost = lazy(() => loadHost().then((m) => ({ default: m.ContextHost })))

/** Mounts the menus of the right button once, at the shell, while the browser is idle; until then the browser shows its own. */
export const ContextLayer = () => {
  const [ready, setReady] = useState(false)
  useEffect(function loadWhileIdle() {
    return whenIdle(() => {
      ContextMenu.preload()
      void loadHost().then(
        () => setReady(true),
        () => undefined,
      )
    })
  }, [])
  return ready ? (
    <Suspense fallback={null}>
      <ContextHost />
    </Suspense>
  ) : null
}
