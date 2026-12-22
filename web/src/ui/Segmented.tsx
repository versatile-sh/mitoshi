import { useId, useRef } from 'react'
import { Carry, regionOf } from './Carry'
import { SegmentHost } from './SegmentHost'

export type SegmentedOption<T extends string> = { value: T; label: string }

export type SegmentedProps<T extends string> = {
  label: string
  value: T
  options: SegmentedOption<T>[]
  onChange: (v: T) => void
}

const MIN_DIGITS = 3

const fitLength = (label: string): number =>
  Math.max(label.length, label.replace(/\d+/g, (d) => d.padEnd(MIN_DIGITS, '0')).length)

export const Segmented = <T extends string>({ label, value, options, onChange }: SegmentedProps<T>) => {
  const name = useId()
  const box = useRef<HTMLDivElement>(null)
  const index = Math.max(
    0,
    options.findIndex((o) => o.value === value),
  )
  return (
    <SegmentHost
      label={label}
      choices={options}
      value={value}
      onSelect={(v) => onChange(options.find((o) => o.value === v)?.value ?? value)}
    >
      <div
        ref={box}
        className="segmented"
        role="radiogroup"
        aria-label={label}
        style={{
          ['--seg-count' as string]: options.length,
          ['--seg-index' as string]: index,
          ['--seg-fit' as string]: `${Math.max(...options.map((o) => fitLength(o.label)))}ch`,
        }}
      >
        <Carry on={value} order={options.map((o) => o.value)} from={box} region={regionOf} />
        <span className="segmented-thumb" aria-hidden />
        {options.map((o) => (
          <label key={o.value} className={o.value === value ? 'segmented-item is-active' : 'segmented-item'}>
            <input
              type="radio"
              name={name}
              value={o.value}
              checked={o.value === value}
              onChange={() => onChange(o.value)}
            />
            <span>{o.label}</span>
          </label>
        ))}
      </div>
    </SegmentHost>
  )
}
