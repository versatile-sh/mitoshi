import { useRef } from 'react'
import { layoutShares, MAX_SEGMENTS, shareText, summaryOf, type ShareDatum } from './donutMath'
import { useShares } from './useShares'

export type ShareStackProps = {
  data: readonly ShareDatum[]
  label: string
  format?: (value: number) => string
  legend?: boolean
  inOrder?: boolean
}

const plainCount = (v: number): string => String(Math.round(v))

/** One stacked horizontal bar of shares for tight spaces: the same segments, colours and "Other" folding as the donut, an optional inline legend, and a text summary for screen readers. `inOrder` keeps the order of `data`, so that the first segments of several bars start on one line. */
export const ShareStack = ({
  data,
  label,
  format = plainCount,
  legend = true,
  inOrder = false,
}: ShareStackProps) => {
  const layout = layoutShares(data, MAX_SEGMENTS, inOrder)
  const summary = summaryOf(label, layout, format)
  const bar = useRef<HTMLSpanElement>(null)
  useShares(bar, layout.slices)
  return (
    <div className="sharestack">
      <span className="sharestack-bar" role="img" aria-label={summary} title={summary} ref={bar}>
        {layout.slices.map((s) => (
          <span key={s.key} className={`sharestack-seg seg-${s.color}`} style={{ flexGrow: s.value }} />
        ))}
      </span>
      {legend && layout.total > 0 ? (
        <ul className="sharestack-legend" aria-label={`${label} legend`}>
          {layout.slices.map((s) => (
            <li key={s.key} className="sharestack-item">
              <span className={`donut-swatch seg-${s.color}`} aria-hidden />
              <span>{s.label}</span>
              <span className="mono muted">{format(s.value)}</span>
              <span className="mono muted">{shareText(s.tenths)}</span>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}
