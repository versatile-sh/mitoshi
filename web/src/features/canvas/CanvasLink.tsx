import { runHref } from '../../app/route'
import { RouteLink } from '../../ui'
import { Glyph } from './glyphs'
import { setRunView } from './viewPref'
import './canvasLink.css'

export type CanvasTarget = { repo: string; id: number; attempt: number }

export const canvasHref = (r: CanvasTarget): string => runHref(r, { tab: 'pipeline' })

export const CanvasLink = ({ run, name }: { run: CanvasTarget; name: string }) => (
  <RouteLink
    className="btn btn-ghost btn-icon cv-open"
    to={canvasHref(run)}
    aria-label={`Open the canvas of ${name}`}
    title="Open canvas"
    onNavigate={() => setRunView('canvas')}
  >
    <Glyph name="canvas" />
  </RouteLink>
)
