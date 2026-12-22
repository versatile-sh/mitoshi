export type TickOption<V extends string> = {
  value: V
  label: string
  hint?: string
  /** Why this one cannot be chosen now. */
  off?: string
}

export type TicksProps<V extends string> = {
  label: string
  options: readonly TickOption<V>[]
  values: readonly string[]
  disabled?: boolean
  onToggle: (value: V, on: boolean) => void
}

/** A list of things to tick, each with one line that says what it means; it waits for the button that sends the form. */
export const Ticks = <V extends string>({ label, options, values, disabled, onToggle }: TicksProps<V>) => (
  <fieldset className="st-ticks" aria-label={label}>
    {options.map((o) => (
      <label key={o.value} className="st-tick">
        <input
          type="checkbox"
          checked={values.includes(o.value)}
          disabled={disabled === true || o.off !== undefined}
          onChange={(e) => onToggle(o.value, e.target.checked)}
        />
        <span className="st-tick-text">
          <span>{o.label}</span>
          {(o.off ?? o.hint) ? <span className="st-help">{o.off ?? o.hint}</span> : null}
        </span>
      </label>
    ))}
  </fieldset>
)
