import { parseRoute, runHref, useHash } from '../../app/route'
import { RouteLink } from '../../ui'
import { Glyph } from './glyphs'
import { setRunView, useRunViewPref } from './viewPref'
import './openCanvas.css'

export type CanvasTarget = { repo: string; id: number; attempt: number }

export const canvasHref = (r: CanvasTarget): string => runHref(r, { tab: 'pipeline' })

const arm = () => setRunView('canvas')

const onPipeline = (hash: string): boolean => {
  const r = parseRoute(hash, '')
  return r.name === 'run' && r.tab === 'pipeline'
}

export const OpenCanvas = ({ run, name }: { run: CanvasTarget; name: string }) => {
  const hash = useHash()
  const [view] = useRunViewPref()
  const here = view === 'canvas' && onPipeline(hash)
  return (
    <RouteLink
      className={`btn btn-secondary cv-open${here ? ' is-on' : ''}`}
      to={canvasHref(run)}
      aria-label={`Open the canvas of ${name}`}
      current={here}
      onNavigate={arm}
    >
      <Glyph name="canvas" />
      <span className="btn-label">Open canvas</span>
    </RouteLink>
  )
}

export const CanvasLink = ({ run, name }: { run: CanvasTarget; name: string }) => (
  <RouteLink
    className="btn btn-ghost btn-icon cv-open"
    to={canvasHref(run)}
    aria-label={`Open the canvas of ${name}`}
    title="Open canvas"
    onNavigate={arm}
  >
    <Glyph name="canvas" />
  </RouteLink>
)
