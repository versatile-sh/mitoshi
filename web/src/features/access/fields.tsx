import type { ReactNode } from 'react'

type FieldProps = { label: string; children: ReactNode }

export const Field = ({ label, children }: FieldProps) => (
  <label className="ac-field">
    <span className="ac-field-label muted">{label}</span>
    {children}
  </label>
)

type TextProps = { label: string; value: string; onChange: (v: string) => void; placeholder?: string }

export const TextField = ({ label, value, onChange, placeholder }: TextProps) => (
  <Field label={label}>
    <input
      className="ac-input"
      type="text"
      value={value}
      placeholder={placeholder}
      autoComplete="off"
      spellCheck={false}
      onChange={(e) => onChange(e.target.value)}
    />
  </Field>
)

type SelectProps = {
  label: string
  value: string
  options: { value: string; label: string }[]
  onChange: (v: string) => void
}

export const SelectField = ({ label, value, options, onChange }: SelectProps) => (
  <Field label={label}>
    <select className="ac-input" value={value} onChange={(e) => onChange(e.target.value)}>
      {options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  </Field>
)
