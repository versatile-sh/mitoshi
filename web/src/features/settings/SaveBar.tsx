import type { MouseEvent, ReactNode } from 'react'
import { plural } from '../../lib/format'
import { Button } from '../../ui'
import { Foot } from './Foot'
import { showSetting } from './settingAnchor'

export type SaveBarProps = {
  /** How many values differ from the saved ones. */
  changes: number
  /** How many of them cannot be saved as they are. */
  wrong?: number
  /** What has to be filled in before it can be saved. */
  missing?: string
  saving: boolean
  /** What the last save did, until the next change. */
  saved?: string
  problem?: string
  /** What the bar says when there is nothing to save. */
  rest?: string
  disabled?: boolean
  onDiscard: () => void
  /** The words of the two buttons, when they are not Save and Discard. */
  labels?: { save: string; drop: string }
  /** True for something new, which can be sent or dropped before anything in it was changed. */
  fresh?: boolean
  /** One more action for the whole section, at the end of the bar. */
  more?: ReactNode
  /** Saves; without it the bar sends the form it stands in. */
  onSave?: () => void
}

type State = { text: string; tone?: 'danger' | 'ok' | 'pending' }

const stateOf = ({ changes, wrong = 0, missing, saving, saved, problem, rest }: SaveBarProps): State => {
  if (saving) return { text: 'Saving' }
  if (problem) return { text: problem, tone: 'danger' }
  if (wrong > 0) return { text: `${plural(wrong, 'value')} cannot be saved yet`, tone: 'danger' }
  if (missing) return { text: missing }
  if (changes > 0) return { text: `${plural(changes, 'change')} not saved`, tone: 'pending' }
  if (saved) return { text: saved, tone: 'ok' }
  return { text: rest ?? 'No changes' }
}

const showWrong = (e: MouseEvent<HTMLButtonElement>): void => {
  const box = e.currentTarget
    .closest('.st-sheet')
    ?.querySelector<HTMLElement>('[aria-invalid="true"], [data-wrong]')
  const row = box?.closest<HTMLElement>('.st-row')
  if (row) showSetting(row)
}

/** The one way to save a section of Settings: how many changes wait, then Save and Discard under the column of the controls; it keeps its place and its height. */
export const SaveBar = (props: SaveBarProps) => {
  const { changes, wrong = 0, missing = '', saving, disabled = false, fresh = false } = props
  const { onDiscard, onSave, more } = props
  const { save, drop } = props.labels ?? { save: 'Save', drop: 'Discard' }
  const state = stateOf(props)
  const idle = !fresh && changes === 0 && wrong === 0
  return (
    <Foot
      label="Save changes"
      tone={state.tone}
      more={more}
      state={
        <>
          {state.text}
          {wrong > 0 && !saving ? (
            <Button variant="ghost" className="st-back" onClick={showWrong}>
              Show it
            </Button>
          ) : null}
        </>
      }
    >
      <Button
        variant="primary"
        disabled={disabled || saving || idle || wrong > 0 || missing !== ''}
        {...(onSave ? { onClick: onSave } : { type: 'submit' as const })}
      >
        {save}
      </Button>
      <Button variant="ghost" disabled={saving || idle} onClick={onDiscard}>
        {drop}
      </Button>
    </Foot>
  )
}
