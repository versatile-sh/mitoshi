import { useState } from 'react'
import { Segmented } from '../../ui'

export type RunViewMode = 'timeline' | 'canvas'

const KEY = 'va-run-view'

const read = (): RunViewMode => {
  try {
    return localStorage.getItem(KEY) === 'canvas' ? 'canvas' : 'timeline'
  } catch {
    return 'timeline'
  }
}

export const useRunViewPref = (): [RunViewMode, (v: RunViewMode) => void] => {
  const [mode, setMode] = useState<RunViewMode>(read)
  const set = (v: RunViewMode) => {
    setMode(v)
    try {
      localStorage.setItem(KEY, v)
    } catch {
      return
    }
  }
  return [mode, set]
}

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
