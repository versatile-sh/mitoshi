import { useId, type ReactNode } from 'react'

export type PillSwitchOption<T extends string> = { value: T; label: string; icon?: ReactNode }

type PillSwitchProps<T extends string> = {
  label: string
  value: T
  options: PillSwitchOption<T>[]
  onChange: (v: T) => void
}

/** Rounded two-or-more option switch whose thumb slides under the checked radio. */
export const PillSwitch = <T extends string>({ label, value, options, onChange }: PillSwitchProps<T>) => {
  const name = useId()
  const index = Math.max(
    0,
    options.findIndex((o) => o.value === value),
  )
  return (
    <div
      className="pill-switch"
      role="radiogroup"
      aria-label={label}
      style={{ ['--pill-count' as string]: options.length, ['--pill-index' as string]: index }}
    >
      <span className="pill-switch-thumb" aria-hidden />
      {options.map((o) => (
        <label
          key={o.value}
          className={o.value === value ? 'pill-switch-item is-active' : 'pill-switch-item'}
        >
          <input
            type="radio"
            name={name}
            value={o.value}
            checked={o.value === value}
            onChange={() => onChange(o.value)}
          />
          {o.icon}
          <span>{o.label}</span>
        </label>
      ))}
    </div>
  )
}
