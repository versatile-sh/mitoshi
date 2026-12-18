import type { MouseEvent } from 'react'
import { parseRoute, runHref, useHash } from '../../app/route'
import { Glyph } from './glyphs'
import { setRunView, useRunViewPref } from './viewPref'
import './openCanvas.css'

export type CanvasTarget = { repo: string; id: number; attempt: number }

export const canvasHref = (r: CanvasTarget): string => runHref(r, { tab: 'pipeline' })

const arm = () => setRunView('canvas')

const armMiddle = (e: MouseEvent<HTMLAnchorElement>) => {
  if (e.button === 1) arm()
}

const onPipeline = (hash: string): boolean => {
  const r = parseRoute(hash, '')
  return r.name === 'run' && r.tab === 'pipeline'
}

export const OpenCanvas = ({ run, name }: { run: CanvasTarget; name: string }) => {
  const hash = useHash()
  const [view] = useRunViewPref()
  const here = view === 'canvas' && onPipeline(hash)
  return (
    <a
      className={`btn btn-secondary cv-open${here ? ' is-on' : ''}`}
      href={canvasHref(run)}
      aria-label={`Open the canvas of ${name}`}
      aria-current={here ? 'page' : undefined}
      onClick={arm}
      onAuxClick={armMiddle}
    >
      <Glyph name="canvas" />
      <span className="btn-label">Open canvas</span>
    </a>
  )
}

export const CanvasLink = ({ run, name }: { run: CanvasTarget; name: string }) => (
  <a
    className="btn btn-ghost btn-icon cv-open"
    href={canvasHref(run)}
    aria-label={`Open the canvas of ${name}`}
    title="Open canvas"
    onClick={arm}
    onAuxClick={armMiddle}
  >
    <Glyph name="canvas" />
  </a>
)
