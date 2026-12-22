import { useEffect } from 'react'
import { panelParam } from '../../lib/panelLink'

/** An address of this page that also brings one of its panels into view. */
export const atPanel = (to: string, id: string): string => `${to}${to.includes('?') ? '&' : '?'}panel=${id}`

/** Scrolls the panel an address points at into view each time `shown` changes, not only when the panel appears. */
export const usePanelInView = (id: string, shown: string): void => {
  useEffect(() => {
    if (panelParam() !== id) return
    document.getElementById(id)?.scrollIntoView({ block: 'nearest' })
  }, [id, shown])
}
