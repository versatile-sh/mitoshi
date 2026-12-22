import type { ExternalStore } from '../../../lib/externalStore'
import { useExternalStore } from '../../../lib/externalStore'
import { Button, Kbd, Tooltip } from '../../../ui'
import './pane.css'

export type ZoomToolsProps = {
  percent: ExternalStore<number>
  zoom: (direction: 1 | -1) => void
  fit: () => void
}

/** How far in the reader is, then zoom out, zoom in and everything at once; the same three keys do it. */
export const ZoomTools = ({ percent, zoom, fit }: ZoomToolsProps) => {
  const level = useExternalStore(percent)
  return (
    <div className="zoom-tools" role="group" aria-label="Zoom">
      <output className="zoom-level mono" aria-label="Zoom level">
        {level}%
      </output>
      <span className="zoom-box">
        <Tooltip title="Zoom out" description={<Kbd>-</Kbd>} placement="below">
          {(bind) => (
            <Button variant="ghost" icon="minus" aria-label="Zoom out" onClick={() => zoom(-1)} {...bind} />
          )}
        </Tooltip>
        <Tooltip title="Zoom in" description={<Kbd>+</Kbd>} placement="below">
          {(bind) => (
            <Button variant="ghost" icon="plus" aria-label="Zoom in" onClick={() => zoom(1)} {...bind} />
          )}
        </Tooltip>
        <Tooltip title="Show everything" description={<Kbd>0</Kbd>} placement="below" align="end">
          {(bind) => (
            <Button variant="ghost" icon="fit" aria-label="Show everything" onClick={fit} {...bind} />
          )}
        </Tooltip>
      </span>
    </div>
  )
}
