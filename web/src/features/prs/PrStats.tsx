import { Skeleton, Tip } from '../../ui'
import type { StatCell } from './derive'

const LABELS = ['Wall time', 'Queue', 'Runner time', 'Billed', 'CPU', 'Memory peak', 'Disk I/O']

/** Available pull request measurements and one explanation for missing telemetry. */
export const PrStats = ({ cells }: { cells: StatCell[] }) => {
  const available = cells.filter((cell) => !cell.quiet)
  const missing = cells.filter((cell) => cell.quiet)
  return (
    <div className="pr-stats-block">
      {available.length > 0 ? (
        <dl className="pr-stats">
          {available.map((cell) => (
            <div key={cell.key} className="pr-stat">
              <dt className="pr-stat-label">
                <Tip tip={cell.hint}>{cell.label}</Tip>
              </dt>
              <dd className="pr-stat-value">{cell.value}</dd>
              {cell.detail ? <dd className="pr-stat-detail mono">{cell.detail}</dd> : null}
            </div>
          ))}
        </dl>
      ) : null}
      {missing.length > 0 ? (
        <p className="pr-stats-hint">
          <strong>Telemetry unavailable:</strong> {missing.map((cell) => cell.label).join(', ')}.
          {missing.some((cell) => cell.group === 'resource')
            ? ' Add the sampler step to collect resource usage.'
            : ' Measurements appear after the latest runs are processed.'}
        </p>
      ) : null}
    </div>
  )
}

/** Loading placeholders for pull request measurements. */
export const PrStatsSkeleton = () => (
  <div className="pr-stats-block">
    <dl className="pr-stats" aria-busy="true">
      {LABELS.map((label) => (
        <div key={label} className="pr-stat is-quiet">
          <dt className="pr-stat-label">{label}</dt>
          <dd className="pr-stat-value">
            <Skeleton lines={1} />
          </dd>
          <dd className="pr-stat-detail" />
        </div>
      ))}
    </dl>
  </div>
)
