import {
  SegmentedControl,
  SegmentedControlIndicator,
  SegmentedControlItem,
} from '@ui-sdk/react/segmented-control'
import type { SegmentedProps } from '../Segmented'

export type { SegmentedProps }

export const Segmented = <T extends string>({ label, value, options, onChange }: SegmentedProps<T>) => (
  <SegmentedControl
    value={value}
    aria-label={label}
    style={{
      ['--seg-count' as string]: options.length,
      ['--seg-fit' as string]: `${Math.max(...options.map((o) => o.label.length))}ch`,
    }}
    onValueChange={(next) => {
      const hit = options.find((o) => o.value === next)
      if (hit) onChange(hit.value)
    }}
  >
    <SegmentedControlIndicator />
    {options.map((o) => (
      <SegmentedControlItem key={o.value} value={o.value}>
        {o.label}
      </SegmentedControlItem>
    ))}
  </SegmentedControl>
)
