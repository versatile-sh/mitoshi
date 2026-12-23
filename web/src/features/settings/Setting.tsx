import type { ReactNode } from 'react'
import { Button, Input, Tip } from '../../ui'
import { settingId, useShownSetting } from './settingAnchor'
import { useLocked } from './Sheet'

type TextProps = { label: ReactNode; help?: ReactNode; htmlFor?: string | undefined; helpId?: string }

const Text = ({ label, help, htmlFor, helpId }: TextProps) => (
  <div className="st-text">
    {htmlFor ? (
      <label className="st-name" htmlFor={htmlFor}>
        {label}
      </label>
    ) : (
      <span className="st-name">{label}</span>
    )}
    {help ? (
      <span className="st-help" id={helpId}>
        {help}
      </span>
    ) : null}
  </div>
)

export type SettingProps = {
  /** The name of the setting in an address and in the search. */
  id: string
  label: ReactNode
  help?: ReactNode
  /** The `id` of the control, so that the name of the setting is its label. */
  htmlFor?: string
  /** Makes the whole row the label of its control, for one that opens a list. */
  opens?: boolean
  /** A row whose control is one switch: on a phone it stays beside the name. */
  toggle?: boolean
  /** A row of a long list: on a small screen what stands beside the control goes under the name. */
  dense?: boolean
  /** What stands beside the control: what it is worth now, the usual values, an error. */
  aside?: ReactNode
  /** Why this one cannot be changed; the section says it when nothing can. */
  off?: string
  /** True for a setting of this browser, which works when the ones of the server are locked. */
  mine?: boolean
  children: ReactNode
}

const Off = ({ why, children }: { why: string; children: ReactNode }) => (
  <Tip tip={why}>
    <fieldset className="st-off" disabled>
      {children}
    </fieldset>
  </Tip>
)

/** One setting: its name and one line of help, its control in the column that all of them share, and what stands beside it. */
export const Setting = ({
  id,
  label,
  help,
  htmlFor,
  opens,
  toggle,
  dense,
  aside,
  off = '',
  mine = false,
  children,
}: SettingProps) => {
  const row = useShownSetting(id)
  const locked = useLocked()
  const why = (mine ? '' : locked) || off
  const Row = opens && !why ? 'label' : 'div'
  const kind = toggle ? 'st-row is-switch' : dense ? 'st-row is-dense' : 'st-row'
  return (
    <Row ref={row} id={settingId(id)} className={kind}>
      <Text label={label} help={help} htmlFor={why ? undefined : htmlFor} helpId={`${settingId(id)}-help`} />
      <div className="st-control">{why ? <Off why={why}>{children}</Off> : children}</div>
      {aside || off ? <div className="st-aside">{off || aside}</div> : null}
    </Row>
  )
}

export type FactProps = {
  id?: string
  label: ReactNode
  help?: ReactNode
  note?: ReactNode
  /** The value needs the whole row, such as a list with columns; it stands under the name. */
  wide?: boolean
  children: ReactNode
}

/** Something the server says and nobody changes here: its name, its value and a note. */
export const Fact = ({ id, label, help, note, wide = false, children }: FactProps) => {
  const row = useShownSetting(id ?? '')
  return (
    <div
      ref={row}
      className={wide ? 'st-row is-wide' : 'st-row is-fact'}
      {...(id ? { id: settingId(id) } : {})}
    >
      <Text label={label} help={help} />
      <div className="st-fact">
        {children}
        {note ? <div className="st-fact-note">{note}</div> : null}
      </div>
    </div>
  )
}

export type NumberBoxProps = {
  id: string
  value: string
  unit?: string
  step?: number | 'any'
  invalid: boolean
  disabled?: boolean
  describedBy?: string
  onChange: (text: string) => void
}

/** A short box for one number with its unit beside it. */
export const NumberBox = ({
  id,
  value,
  unit,
  step = 1,
  invalid,
  disabled = false,
  describedBy,
  onChange,
}: NumberBoxProps) => (
  <span className="st-num">
    <Input
      mono
      id={id}
      type="number"
      inputMode="decimal"
      step={step}
      value={value}
      disabled={disabled}
      aria-invalid={invalid ? true : undefined}
      {...(describedBy ? { 'aria-describedby': describedBy } : {})}
      onChange={(e) => onChange(e.target.value)}
    />
    {unit ? <span className="st-unit">{unit}</span> : null}
  </span>
)

export type StandingProps = {
  error?: string | undefined
  /** The value in force, when the box holds another one; empty when it is too long to say. */
  was?: string | undefined
  /** What a person can compare the value with: the default, the usual values or the limits. */
  facts?: ReactNode
  /** True when the saved value is not the default one. */
  custom?: boolean
  /** The words of the button that goes back to the default. */
  backLabel?: string
  disabled?: boolean
  onReset?: () => void
}

/** Says of a value what a person has to know: that it is wrong, that it is not saved, that it is not the usual one, and the way back. */
export const Standing = ({
  error,
  was,
  facts,
  custom,
  backLabel = 'Use the default',
  disabled,
  onReset,
}: StandingProps) => {
  const back =
    onReset && !disabled ? (
      <Button variant="ghost" className="st-back" onClick={onReset}>
        {was === undefined ? backLabel : 'Undo'}
      </Button>
    ) : null
  if (error)
    return (
      <>
        <span className="field-error" role="alert">
          {error}
        </span>
        {was === undefined ? null : back}
      </>
    )
  if (was !== undefined)
    return (
      <>
        <span className={facts ? 'st-pending' : 'st-pending is-alone'}>
          Not saved{was === '' ? null : <span className="st-was">, was {was}</span>}
        </span>
        {back}
      </>
    )
  if (!custom && !facts) return null
  return (
    <>
      <span>
        {custom ? <strong className="st-changed">Changed. </strong> : null}
        {facts}
      </span>
      {custom ? back : null}
    </>
  )
}
