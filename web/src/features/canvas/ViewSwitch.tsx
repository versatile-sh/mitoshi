import { PillSwitch } from '../../ui'
import { Glyph } from './glyphs'
import { setRunView, useRunViewPref } from './viewPref'

/** Switches the Pipeline tab between the canvas and the timeline; the choice is remembered. */
export const ViewSwitch = () => {
  const [view] = useRunViewPref()
  return (
    <PillSwitch
      label="Run view"
      value={view}
      onChange={setRunView}
      options={[
        { value: 'canvas', label: 'Canvas', icon: <Glyph name="canvas" size={14} /> },
        { value: 'timeline', label: 'Timeline', icon: <Glyph name="timeline" size={14} /> },
      ]}
    />
  )
}
