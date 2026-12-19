import { cloneElement, useId, type ReactElement, type ReactNode } from 'react'

type ControlProps = { id?: string; 'aria-describedby'?: string; 'aria-invalid'?: boolean }

export type FieldProps = {
  label: ReactNode
  hint?: ReactNode
  error?: string | undefined
  children: ReactElement<ControlProps>
}

/** A labelled form control with an optional hint, replaced by the error when there is one; the note is linked by `aria-describedby`, never part of the name. */
export const Field = ({ label, hint, error, children }: FieldProps) => {
  const uid = useId()
  const controlId = children.props.id ?? `${uid}-control`
  const noteId = `${uid}-note`
  const note = error ?? hint
  return (
    <div className="field">
      <label className="field-label" htmlFor={controlId}>
        {label}
      </label>
      {cloneElement(children, {
        id: controlId,
        ...(note ? { 'aria-describedby': noteId } : {}),
        ...(error ? { 'aria-invalid': true } : {}),
      })}
      {error ? (
        <span id={noteId} className="field-error" role="alert">
          {error}
        </span>
      ) : hint ? (
        <span id={noteId} className="field-hint muted">
          {hint}
        </span>
      ) : null}
    </div>
  )
}

export type TextFieldProps = {
  label: string
  value: string
  onChange: (v: string) => void
  placeholder?: string
  type?: 'text' | 'date'
}

export const TextField = ({ label, value, onChange, placeholder, type = 'text' }: TextFieldProps) => (
  <Field label={label}>
    <input
      className="field-input"
      type={type}
      value={value}
      placeholder={placeholder}
      autoComplete="off"
      spellCheck={false}
      onChange={(e) => onChange(e.target.value)}
    />
  </Field>
)

export type SelectFieldProps = {
  label: string
  value: string
  options: { value: string; label: string }[]
  onChange: (v: string) => void
}

export const SelectField = ({ label, value, options, onChange }: SelectFieldProps) => (
  <Field label={label}>
    <select className="field-input" value={value} onChange={(e) => onChange(e.target.value)}>
      {options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  </Field>
)
