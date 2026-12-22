type SwitchBase = {
  checked: boolean
  onChange: (checked: boolean) => void
  /** Greys the switch out; say why in a tooltip or beside it. */
  disabled?: boolean
}

export type SwitchProps = SwitchBase &
  (
    | {
        label: string
        id?: string
        /** Keeps the label for assistive tech only, for a switch whose card already names it. */
        hideLabel?: boolean
      }
    | { label?: undefined; id: string; hideLabel?: undefined }
  )

/** An on and off control that carries its own label, or only the `id` that a label elsewhere points to. */
export const Switch = ({ label, id, checked, onChange, hideLabel, disabled = false }: SwitchProps) => (
  <label className="switch">
    <input
      type="checkbox"
      role="switch"
      id={id}
      checked={checked}
      disabled={disabled}
      onChange={(e) => onChange(e.target.checked)}
    />
    <span className="switch-track" aria-hidden>
      <span className="switch-thumb" />
    </span>
    {label ? (
      <span className={hideLabel ? 'switch-label visually-hidden' : 'switch-label'}>{label}</span>
    ) : null}
  </label>
)
