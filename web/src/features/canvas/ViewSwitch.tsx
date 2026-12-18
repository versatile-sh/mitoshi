import { go } from '../../app/navigate'
import { parseRoute, useHash } from '../../app/route'
import { PillSwitch } from '../../ui'
import { canvasHref, type CanvasTarget } from './CanvasLink'
import { Glyph } from './glyphs'
import { setRunView, useRunViewPref, type RunViewMode } from './viewPref'

const onPipeline = (hash: string): boolean => {
  const r = parseRoute(hash, '')
  return r.name === 'run' && r.tab === 'pipeline'
}

/** Switches the stored run view and opens the Pipeline tab when it is not showing. */
export const ViewSwitch = ({ run }: { run: CanvasTarget }) => {
  const hash = useHash()
  const [view] = useRunViewPref()
  const choose = (v: RunViewMode) => {
    setRunView(v)
    if (!onPipeline(hash)) go(canvasHref(run))
  }
  return (
    <PillSwitch
      label="Run view"
      value={view}
      onChange={choose}
      options={[
        { value: 'canvas', label: 'Canvas', icon: <Glyph name="canvas" size={14} /> },
        { value: 'timeline', label: 'Timeline', icon: <Glyph name="timeline" size={14} /> },
      ]}
    />
  )
}
