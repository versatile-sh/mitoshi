import type { ReactNode, RefObject } from 'react'
import { useSearch } from '../app/urlState'
import { Button } from './Button'
import { lazyTrigger, type Gate } from './lazy'

export type PanelMenuProps = {
  id: string
  title: string
  target: RefObject<HTMLElement | null>
  data?: unknown
  children: ReactNode
}

const useViewing = ({ id }: PanelMenuProps): boolean =>
  new URLSearchParams(useSearch()).get('viewPanel') === id

const PanelMenuStatic = ({ title, gate }: PanelMenuProps & { gate: Gate }) => (
  <div className="panel-menu" {...gate.root}>
    <Button
      variant="ghost"
      icon="more"
      aria-label={`Menu of ${title}`}
      aria-haspopup="menu"
      aria-expanded={false}
      onClick={gate.open}
    />
  </div>
)

/** The menu of a panel (view, inspect, copy for AI, share link, and the table and the files of its charts) with its dialogs; the chunk loads on first intent or when the URL names the panel. */
export const PanelMenu = lazyTrigger<PanelMenuProps>(
  () => import('./sdk/PanelMenu').then((m) => m.PanelMenu),
  PanelMenuStatic,
  useViewing,
)
