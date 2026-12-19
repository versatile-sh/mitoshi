export type SwitchProps = {
  label: string
  checked: boolean
  onChange: (checked: boolean) => void
  /** Keeps the label for assistive tech only, for a switch whose card already names it. */
  hideLabel?: boolean
}

export const Switch = ({ label, checked, onChange, hideLabel }: SwitchProps) => (
  <label className="switch">
    <input type="checkbox" role="switch" checked={checked} onChange={(e) => onChange(e.target.checked)} />
    <span className="switch-track" aria-hidden>
      <span className="switch-thumb" />
    </span>
    <span className={hideLabel ? 'switch-label visually-hidden' : 'switch-label'}>{label}</span>
  </label>
)
