import { useEffect, useRef, type ReactNode } from 'react'
import { Button } from '../../ui'
import { showAnswer } from './settingAnchor'

export type InlineFormProps = {
  label: string
  submitLabel: string
  busyLabel: string
  busy: boolean
  /** Why the form cannot be sent as it is; the button waits until it is empty. */
  missing?: string
  problem?: string
  onSubmit: () => void
  onCancel: () => void
  /** More actions after Cancel, such as removing the thing that is being edited. */
  more?: ReactNode
  children: ReactNode
}

const FIELDS = 'input:not(:disabled), select:not(:disabled), textarea:not(:disabled)'

/** A form that opens where its button is: the focus goes to its first field and, when it closes, back to where it was; Escape closes it, and its actions stand under the column of the controls. */
export const InlineForm = ({
  label,
  submitLabel,
  busyLabel,
  busy,
  missing = '',
  problem = '',
  onSubmit,
  onCancel,
  more,
  children,
}: InlineFormProps) => {
  const form = useRef<HTMLFormElement>(null)
  useEffect(function borrowFocus() {
    const opener = document.activeElement
    form.current?.querySelector<HTMLElement>(FIELDS)?.focus()
    return () => {
      if (document.activeElement === document.body && opener instanceof HTMLElement && opener.isConnected)
        opener.focus({ preventScroll: true })
    }
  }, [])
  return (
    <form
      ref={form}
      className="st-inline"
      aria-label={label}
      noValidate
      onSubmit={(e) => {
        e.preventDefault()
        if (!busy && missing === '') onSubmit()
      }}
      onKeyDown={(e) => {
        if (e.key !== 'Escape' || e.defaultPrevented) return
        e.stopPropagation()
        if (!busy) onCancel()
      }}
    >
      {children}
      <div className="st-row">
        <span className="st-text" />
        <div className="st-control">
          <Button
            type="submit"
            variant="primary"
            busy={busy}
            busyLabel={busyLabel}
            disabled={!busy && missing !== ''}
          >
            {submitLabel}
          </Button>
          <Button variant="ghost" busy={busy} onClick={onCancel}>
            Cancel
          </Button>
          {more}
        </div>
        <div className="st-aside">
          {problem ? (
            <span ref={showAnswer} className="field-error" role="alert">
              {problem}
            </span>
          ) : (
            missing
          )}
        </div>
      </div>
    </form>
  )
}
