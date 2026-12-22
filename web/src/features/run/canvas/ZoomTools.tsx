import type { ExternalStore } from '../../../lib/externalStore'
import { useExternalStore } from '../../../lib/externalStore'
import { Button, Kbd, Tooltip } from '../../../ui'

export type ZoomToolsProps = {
  percent: ExternalStore<number>
  zoom: (direction: 1 | -1) => void
  fit: () => void
}

/** Zoom out, how far in the reader is, zoom in, and everything at once; the same three keys do it. */
export const ZoomTools = ({ percent, zoom, fit }: ZoomToolsProps) => {
  const level = useExternalStore(percent)
  return (
    <div className="zoom-tools" role="group" aria-label="Zoom">
      <Tooltip title="Zoom out" description={<Kbd>-</Kbd>} placement="below">
        {(bind) => (
          <Button variant="ghost" icon="minus" aria-label="Zoom out" onClick={() => zoom(-1)} {...bind} />
        )}
      </Tooltip>
      <output className="zoom-level mono" aria-label="Zoom level">
        {level}%
      </output>
      <Tooltip title="Zoom in" description={<Kbd>+</Kbd>} placement="below">
        {(bind) => (
          <Button variant="ghost" icon="plus" aria-label="Zoom in" onClick={() => zoom(1)} {...bind} />
        )}
      </Tooltip>
      <Tooltip title="Show everything" description={<Kbd>0</Kbd>} placement="below" align="end">
        {(bind) => <Button variant="ghost" icon="fit" aria-label="Show everything" onClick={fit} {...bind} />}
      </Tooltip>
    </div>
  )
}
