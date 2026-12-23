import { lazy, Suspense, useEffect, useState } from 'react'
import { whenIdle } from '../../lib/idle'
import { ContextMenu } from '../../ui'
import { asked, summoned } from './asked'

const loadHost = () => import('./ContextHost')
const ContextHost = lazy(() => loadHost().then((m) => ({ default: m.ContextHost })))

/** Mounts the menus of the right button once, at the shell, while the browser is idle, or as soon as a menu or a question is asked for; until then the browser shows its own. */
export const ContextLayer = () => {
  const [ready, setReady] = useState(false)
  useEffect(function bringTheMenus() {
    const bring = (): void => {
      ContextMenu.preload()
      void loadHost().then(
        () => setReady(true),
        () => undefined,
      )
    }
    const stops = [whenIdle(bring), summoned.subscribe(bring), asked.subscribe(bring)]
    return () => stops.forEach((stop) => stop())
  }, [])
  return ready ? (
    <Suspense fallback={null}>
      <ContextHost />
    </Suspense>
  ) : null
}
