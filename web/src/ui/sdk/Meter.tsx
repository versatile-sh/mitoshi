import { Progress, ProgressIndicator, ProgressTrack } from '@ui-sdk/react/progress'
import type { MeterProps } from '../Meter'

export type { MeterProps }

export const Meter = ({ value, label, tone = 'accent', indeterminate, marker }: MeterProps) => {
  const v = Math.max(0, Math.min(100, value))
  return (
    <Progress
      render={<span />}
      value={indeterminate ? null : v}
      aria-label={label}
      data-tone={tone}
      style={{ ['--fill' as string]: indeterminate ? undefined : v / 100 }}
    >
      <ProgressTrack render={<span />}>
        <ProgressIndicator render={<span />} />
      </ProgressTrack>
      {marker !== undefined ? (
        <span data-slot="meter-marker" style={{ insetInlineStart: `${Math.min(100, marker)}%` }} />
      ) : null}
    </Progress>
  )
}
