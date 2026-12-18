import type { ReactNode } from 'react'
import { Button } from '../../ui'
import { Breadcrumb, type Crumb } from './Breadcrumb'
import type { FullPhase } from './useFullscreen'
import { Glyph } from './glyphs'
import { useZoomPercent, type Viewport } from './useViewport'
import type { SubDir } from './types'

export type HudProps = {
  vp: Viewport
  flow: SubDir
  onFlow: (f: SubDir) => void
  canCollapse: boolean
  onCollapseAll: () => void
  hasGroups: boolean
  allOpen: boolean
  onToggleGroups: () => void
  crumbs: Crumb[]
  phase: FullPhase
  onFull: () => void
  corner?: ReactNode
}

const ZoomLabel = ({ vp }: { vp: Viewport }) => {
  const percent = useZoomPercent(vp.store)
  return (
    <button
      type="button"
      className="cv-zoom mono"
      data-cv-ui
      aria-label={`Zoom ${percent}%. Reset to 100%`}
      title="Reset to 100% (1)"
      onClick={vp.zoomOne}
    >
      {percent}%
    </button>
  )
}

export const Hud = ({
  vp,
  flow,
  onFlow,
  canCollapse,
  onCollapseAll,
  hasGroups,
  allOpen,
  onToggleGroups,
  crumbs,
  phase,
  onFull,
  corner,
}: HudProps) => (
  <div className="cv-hud" data-cv-ui>
    <div className="cv-tools" data-cv-ui>
      <Button className="btn-icon" aria-label="Zoom out" title="Zoom out (-)" onClick={vp.zoomOut}>
        <Glyph name="minus" />
      </Button>
      <ZoomLabel vp={vp} />
      <Button className="btn-icon" aria-label="Zoom in" title="Zoom in (+)" onClick={vp.zoomIn}>
        <Glyph name="plus" />
      </Button>
      <Button
        className="btn-icon"
        aria-label="Fit graph to screen"
        title="Fit to screen (0)"
        onClick={vp.fit}
      >
        <Glyph name="fit" />
      </Button>
      <span className="cv-tools-sep" aria-hidden />
      <Button
        className="btn-icon"
        aria-label="Lay the graph out left to right"
        title="Left to right"
        aria-pressed={flow === 'right'}
        onClick={() => onFlow('right')}
      >
        <Glyph name="flow-right" />
      </Button>
      <Button
        className="btn-icon"
        aria-label="Lay the graph out top to bottom"
        title="Top to bottom"
        aria-pressed={flow === 'down'}
        onClick={() => onFlow('down')}
      >
        <Glyph name="flow-down" />
      </Button>
      <Button
        className="btn-icon"
        aria-label="Collapse all steps"
        title="Collapse all steps"
        disabled={!canCollapse}
        onClick={onCollapseAll}
      >
        <Glyph name="collapse-all" />
      </Button>
      {hasGroups ? (
        <Button
          className="btn-icon"
          aria-label={allOpen ? 'Collapse all matrices' : 'Expand all matrices'}
          title={allOpen ? 'Collapse all matrices' : 'Expand all matrices'}
          aria-pressed={allOpen}
          onClick={onToggleGroups}
        >
          <Glyph name={allOpen ? 'stack' : 'unstack'} />
        </Button>
      ) : null}
      <span className="cv-tools-sep" aria-hidden />
      <Button
        className="btn-icon"
        aria-label={phase === 'on' ? 'Exit full screen' : 'Full screen'}
        title={phase === 'on' ? 'Exit full screen (Esc)' : 'Full screen (F)'}
        aria-pressed={phase === 'on'}
        onClick={onFull}
      >
        <Glyph name={phase === 'on' ? 'exit-full' : 'fullscreen'} />
      </Button>
    </div>
    <Breadcrumb crumbs={crumbs} />
    {corner ? <div className="cv-corner">{corner}</div> : null}
  </div>
)
