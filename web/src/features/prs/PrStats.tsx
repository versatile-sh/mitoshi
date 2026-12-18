import { Skeleton, Tip } from '../../ui'
import { hasQuietResources, type StatCell } from './derive'

const LABELS = ['Wall time', 'Queue', 'Runner time', 'Billed', 'CPU', 'Memory peak', 'Disk I/O']

/** The one-row strip of time, cost and resource cells under the page header. */
export const PrStats = ({ cells }: { cells: StatCell[] }) => (
  <div className="pr-stats-block">
    <dl className="pr-stats">
      {cells.map((c) => (
        <div key={c.key} className={c.quiet ? 'pr-stat is-quiet' : 'pr-stat'}>
          <dt className="pr-stat-label">
            <Tip tip={c.hint}>{c.label}</Tip>
          </dt>
          <dd className="pr-stat-value">{c.value}</dd>
          <dd className="pr-stat-detail mono">{c.detail}</dd>
        </div>
      ))}
    </dl>
    {hasQuietResources(cells) ? (
      <p className="pr-stats-hint">CPU, memory and disk need the sampler step in the workflow.</p>
    ) : null}
  </div>
)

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
