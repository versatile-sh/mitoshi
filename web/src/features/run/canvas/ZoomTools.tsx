import type { ExternalStore } from '../../../lib/externalStore'
import { useExternalStore } from '../../../lib/externalStore'
import { Button, Kbd, Tooltip } from '../../../ui'
import './pane.css'
import type { Zooming } from './zooming'

export type ZoomToolsProps = {
  zooming: ExternalStore<Zooming>
  zoom: (direction: 1 | -1) => void
  fit: () => void
}

/** How far in the reader is, then zoom out, zoom in and everything at once; the same three keys do it. */
export const ZoomTools = ({ zooming, zoom, fit }: ZoomToolsProps) => {
  const { percent, start, out, in: closer, next } = useExternalStore(zooming)
  const whole = next === 'start' ? `Back to ${start}%` : 'Show everything'
  return (
    <div className="zoom-tools" role="group" aria-label="Zoom">
      <output className="zoom-level mono" aria-label="Zoom level">
        {next === 'start' ? 'Fit' : percent === null ? null : `${percent}%`}
      </output>
      <span className="zoom-box">
        <Tooltip title="Zoom out" description={<Kbd>-</Kbd>} placement="below" disabled={!out}>
          {(bind) => (
            <Button
              variant="ghost"
              icon="minus"
              aria-label="Zoom out"
              aria-disabled={!out}
              onClick={() => zoom(-1)}
              {...bind}
            />
          )}
        </Tooltip>
        <Tooltip title="Zoom in" description={<Kbd>+</Kbd>} placement="below" disabled={!closer}>
          {(bind) => (
            <Button
              variant="ghost"
              icon="plus"
              aria-label="Zoom in"
              aria-disabled={!closer}
              onClick={() => zoom(1)}
              {...bind}
            />
          )}
        </Tooltip>
        <Tooltip
          title={whole}
          description={<Kbd>0</Kbd>}
          placement="below"
          align="end"
          disabled={next === null}
        >
          {(bind) => (
            <Button
              variant="ghost"
              icon="fit"
              aria-label={whole}
              aria-disabled={next === null}
              onClick={fit}
              {...bind}
            />
          )}
        </Tooltip>
      </span>
    </div>
  )
}
