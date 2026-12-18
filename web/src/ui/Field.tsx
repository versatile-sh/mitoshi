import type { ReactNode } from 'react'

export type FieldProps = {
  label: ReactNode
  hint?: ReactNode
  error?: string | undefined
  children: ReactNode
}

/** A labelled form control with an optional hint, replaced by the error when there is one. */
export const Field = ({ label, hint, error, children }: FieldProps) => (
  <label className="field">
    <span className="field-label">{label}</span>
    {children}
    {error ? (
      <span className="field-error" role="alert">
        {error}
      </span>
    ) : hint ? (
      <span className="field-hint muted">{hint}</span>
    ) : null}
  </label>
)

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
