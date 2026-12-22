import type { ReactNode } from 'react'
import { plural } from '../../lib/format'
import { Button } from '../../ui'

export type SaveBarProps = {
  /** How many values differ from the saved ones. */
  changes: number
  /** How many of them cannot be saved as they are. */
  wrong?: number
  saving: boolean
  /** What the last save did, until the next change. */
  saved?: string
  problem?: string
  /** What the bar says when there is nothing to save. */
  rest?: string
  disabled?: boolean
  onDiscard: () => void
  /** One more action for the whole section, at the end of the bar. */
  more?: ReactNode
}

type State = { text: string; tone?: 'danger' | 'ok' | 'pending' }

const stateOf = ({ changes, wrong = 0, saving, saved, problem, rest }: SaveBarProps): State => {
  if (saving) return { text: 'Saving' }
  if (problem) return { text: problem, tone: 'danger' }
  if (wrong > 0) return { text: `${plural(wrong, 'value')} cannot be saved yet`, tone: 'danger' }
  if (changes > 0) return { text: `${plural(changes, 'change')} not saved`, tone: 'pending' }
  if (saved) return { text: saved, tone: 'ok' }
  return { text: rest ?? 'No changes' }
}

/** The one way to save a section of Settings: how many changes wait, then Save and Discard under the column of the controls; it keeps its place and its height. */
export const SaveBar = (props: SaveBarProps) => {
  const { changes, wrong = 0, saving, disabled = false, onDiscard, more } = props
  const state = stateOf(props)
  const idle = changes === 0 && wrong === 0
  return (
    <div className="st-foot" role="group" aria-label="Save changes">
      <div className="st-foot-row">
        <p
          className={
            state.tone === 'pending'
              ? 'st-foot-state st-pending'
              : state.tone
                ? `st-foot-state is-${state.tone}`
                : 'st-foot-state'
          }
          role="status"
        >
          {state.text}
        </p>
        <div className="st-foot-acts">
          <Button variant="primary" type="submit" disabled={disabled || saving || idle || wrong > 0}>
            Save
          </Button>
          <Button variant="ghost" disabled={saving || idle} onClick={onDiscard}>
            Discard
          </Button>
        </div>
        {more ? <div className="st-foot-more">{more}</div> : null}
      </div>
    </div>
  )
}
