import { Chart, type Series } from './charts'
import type { Frame } from './derive'

/** What a chart means and what a good reading looks like, as a two-row definition aligned to the plot's left edge. */
export const Note = ({ means, good }: { means: string; good: string }) => (
  <dl className="tr-note">
    <div>
      <dt>Means</dt>
      <dd>{means}</dd>
    </div>
    <div>
      <dt>Good</dt>
      <dd>{good}</dd>
    </div>
  </dl>
)

const rate = (v: number): string => `${Number(v.toFixed(1))}%`

/** The dashed, muted line that carries the previous period's values over the current intervals. */
export const previousSeries = (
  id: string,
  tone: Series['tone'],
  label: string,
  values: (number | null)[],
  format: (v: number) => string,
): Series => ({ id, kind: 'line', tone, label, values, format, dashed: true, previous: true })

/** The share of finished runs that failed in each interval, as bars from a zero baseline; `previous` adds the earlier period as a dashed line. */
export const FailureRateChart = ({ frame, previous }: { frame: Frame; previous?: (number | null)[] }) => (
  <Chart
    label="Failure rate per interval"
    frame={frame}
    axis="percent"
    floor={10}
    series={[
      {
        id: 'rate',
        kind: 'bar',
        tone: 'failed',
        label: 'failed',
        values: frame.buckets.map((b) => (b.finished === 0 ? null : (100 * b.failed) / b.finished)),
        format: rate,
      },
      ...(previous ? [previousSeries('rate-previous', 'failed', 'previous period', previous, rate)] : []),
    ]}
    detail={(b) => (b.finished === 0 ? null : `${b.failed} of ${b.finished} finished runs failed`)}
    vacant={(b) => (b.runs === 0 ? 'No run in this interval' : 'No run finished in this interval')}
  />
)
