import { Segmented } from '../../ui'
import { usePersisted } from './usePersisted'

export type RunViewMode = 'timeline' | 'canvas'

const KEY = 'mitoshi-run-view'

const MODES: readonly RunViewMode[] = ['timeline', 'canvas']

export const useRunViewPref = (): [RunViewMode, (v: RunViewMode) => void] =>
  usePersisted<RunViewMode>(KEY, 'timeline', MODES)

export const ViewToggle = ({
  value,
  onChange,
}: {
  value: RunViewMode
  onChange: (v: RunViewMode) => void
}) => (
  <div className="cv-toggle">
    <Segmented
      label="Run view"
      value={value}
      onChange={onChange}
      options={[
        { value: 'timeline', label: 'Timeline' },
        { value: 'canvas', label: 'Canvas' },
      ]}
    />
  </div>
)
