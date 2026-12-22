import { cloneElement, useId, type ComponentProps, type ReactElement, type ReactNode } from 'react'

type ControlProps = { id?: string; 'aria-describedby'?: string; 'aria-invalid'?: boolean }

export type FieldProps = {
  label: ReactNode
  hideLabel?: boolean
  hint?: ReactNode
  error?: string | undefined
  children: ReactElement<ControlProps>
}

/** A labelled form control with an optional hint, replaced by the error when there is one; the note is linked by `aria-describedby`, never part of the name. `hideLabel` keeps the label for screen readers only, where a column head already says it. */
export const Field = ({ label, hideLabel = false, hint, error, children }: FieldProps) => {
  const uid = useId()
  const controlId = children.props.id ?? `${uid}-control`
  const noteId = `${uid}-note`
  const note = error ?? hint
  return (
    <div className="field">
      <label className={hideLabel ? 'visually-hidden' : 'field-label'} htmlFor={controlId}>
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

export type InputProps = Omit<ComponentProps<'input'>, 'className'> & { mono?: boolean }

/** The bare text control of a form: monospace with `mono`; put it inside a `Field` for its label and note. */
export const Input = ({ mono = false, ...rest }: InputProps) => (
  <input
    className={mono ? 'field-input mono' : 'field-input'}
    autoComplete="off"
    spellCheck={false}
    {...rest}
  />
)

export type TextareaProps = Omit<ComponentProps<'textarea'>, 'className'> & { mono?: boolean }

/** The bare multi-line control: one row tall until `rows` says more, resizable by height only. */
export const Textarea = ({ mono = false, ...rest }: TextareaProps) => (
  <textarea className={mono ? 'field-input field-textarea mono' : 'field-input field-textarea'} {...rest} />
)

export type SelectProps = Omit<ComponentProps<'select'>, 'className'>

/** The bare native select with the control chrome; put it inside a `Field` or give it an `aria-label`. */
export const Select = (props: SelectProps) => <select className="field-input" {...props} />

export type TextFieldType = 'text' | 'date' | 'datetime-local' | 'number' | 'password' | 'email' | 'url'

export type TextFieldProps = Omit<InputProps, 'value' | 'onChange' | 'type'> & {
  label: string
  value: string
  onChange: (v: string) => void
  type?: TextFieldType
  hint?: ReactNode
  error?: string | undefined
}

/** A labelled text input; `type` also takes `datetime-local`, `mono` sets the code face, and `hint` or `error` become its linked note. */
export const TextField = ({
  label,
  value,
  onChange,
  type = 'text',
  hint,
  error,
  ...rest
}: TextFieldProps) => (
  <Field label={label} hint={hint} error={error}>
    <Input type={type} value={value} onChange={(e) => onChange(e.target.value)} {...rest} />
  </Field>
)

export type SelectFieldProps = {
  label: string
  value: string
  options: { value: string; label: string }[]
  onChange: (v: string) => void
  hint?: ReactNode
  error?: string | undefined
  disabled?: boolean
}

/** A labelled select over a list of `{ value, label }` options. */
export const SelectField = ({ label, value, options, onChange, hint, error, disabled }: SelectFieldProps) => (
  <Field label={label} hint={hint} error={error}>
    <Select value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
      {options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </Select>
  </Field>
)
