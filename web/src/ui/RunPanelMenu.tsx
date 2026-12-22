import type { RefObject } from 'react'
import { Button } from './Button'
import { lazyTrigger, type Gate } from './lazy'

export type PanelTools = { data?: unknown; ai?: string }

export type RunPanelMenuProps = {
  id: string
  title: string
  target: RefObject<HTMLElement | null>
  tools: PanelTools
}

const RunPanelMenuStatic = ({ title, gate }: RunPanelMenuProps & { gate: Gate }) => (
  <span className="panel-menu" {...gate.root}>
    <Button
      variant="ghost"
      icon="more"
      aria-label={`Panel menu: ${title}`}
      aria-haspopup="menu"
      aria-expanded={false}
      onClick={gate.open}
    />
  </span>
)

/** The menu of a run panel (fullscreen, inspect, copy for AI, share link, and the table and the files of its charts); its chunk loads on first intent. */
export const RunPanelMenu = lazyTrigger<RunPanelMenuProps>(
  () => import('./sdk/RunPanelMenu').then((m) => m.RunPanelMenu),
  RunPanelMenuStatic,
)
