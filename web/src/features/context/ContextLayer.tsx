import { Suspense, useEffect, useState } from 'react'
import { whenIdle } from '../../lib/idle'
import { part } from '../../lib/part'
import { ContextMenu } from '../../ui'
import { PanelMenu } from '../../ui/PanelMenu'
import { RunPanelMenu } from '../../ui/RunPanelMenu'
import { asked, summoned } from './asked'

const ContextHost = part(
  () => import('./ContextHost'),
  (m) => m.ContextHost,
)

/** Mounts the menus of the right button once, at the shell, while the browser is idle, or as soon as a menu or a question is asked for; until then the browser shows its own. */
export const ContextLayer = () => {
  const [ready, setReady] = useState(false)
  useEffect(function bringTheMenus() {
    const bring = (): void => {
      for (const menu of [ContextMenu, PanelMenu, RunPanelMenu]) menu.preload()
      void ContextHost.warm().then(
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
