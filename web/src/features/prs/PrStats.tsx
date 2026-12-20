import type { CSSProperties, ReactNode } from 'react'
import { duration, plural, usd } from '../../lib/format'
import { Delta, Skeleton, Tip } from '../../ui'
import type { BaseDelta } from './baseline'
import type { StatCell } from './derive'

const columns = (n: number): CSSProperties => ({ ['--stat-n' as string]: n })

const LABELS = ['Wall time', 'Queue', 'Runner time', 'Billed', 'CPU', 'Memory peak', 'Disk I/O']

const VersusBase = ({ delta }: { delta: BaseDelta }) => {
  const names = delta.workflows.map((w) => w.workflow).join(', ')
  const samples = Math.max(...delta.workflows.map((w) => w.samples))
  return (
    <Tip
      tip={`${duration(delta.head_s)} here against ${duration(delta.base_s)} on ${delta.base}: the median of up to ${plural(samples, 'successful run')} of ${names} there`}
    >
      <span className="pr-vs">
        <Delta pct={delta.pct} steady />
        <span className="muted">vs {delta.base}</span>
      </span>
    </Tip>
  )
}

const CostVersusBase = ({ cost, base }: { cost: NonNullable<BaseDelta['cost']>; base: string }) => (
  <Tip tip={`${usd(cost.head)} here against ${usd(cost.base)} for the same workflows on ${base}`}>
    <span className="pr-vs">
      <Delta pct={cost.pct} steady />
      <span className="muted">vs {base}</span>
    </span>
  </Tip>
)

const detailOf = (cell: StatCell, delta: BaseDelta | null): ReactNode => {
  if (cell.key === 'wall' && delta) return <VersusBase delta={delta} />
  if (cell.key === 'billed' && delta?.cost)
    return (
      <span className="pr-vs">
        <span>{cell.detail}</span>
        <CostVersusBase cost={delta.cost} base={delta.base} />
      </span>
    )
  return cell.detail
}

/** Available pull request measurements, the wall time and cost against the base branch, and one explanation for missing telemetry. */
export const PrStats = ({ cells, delta }: { cells: StatCell[]; delta: BaseDelta | null }) => {
  const available = cells.filter((cell) => !cell.quiet)
  const missing = cells.filter((cell) => cell.quiet)
  const hint =
    missing.length > 0 ? (
      <p className="pr-stats-hint">
        <strong>Telemetry unavailable:</strong> {missing.map((cell) => cell.label).join(', ')}.
        {missing.some((cell) => cell.group === 'resource')
          ? ' Add the sampler step to collect resource usage.'
          : ' Measurements appear after the latest runs are processed.'}
      </p>
    ) : null
  const inline = hint !== null && available.length <= 4
  return (
    <div className="pr-stats-block">
      {available.length > 0 ? (
        <dl
          className={available.length > 4 ? 'pr-stats is-many' : 'pr-stats'}
          style={columns(available.length + (inline ? 2 : 0))}
        >
          {available.map((cell) => {
            const extra = detailOf(cell, delta)
            return (
              <div key={cell.key} className="pr-stat">
                <dt className="pr-stat-label">
                  <Tip tip={cell.hint}>{cell.label}</Tip>
                </dt>
                <dd className="pr-stat-value">{cell.value}</dd>
                <dd className="pr-stat-detail mono">{extra ?? ' '}</dd>
              </div>
            )
          })}
          {inline ? <div className="pr-stats-aside">{hint}</div> : null}
        </dl>
      ) : null}
      {inline ? null : hint}
    </div>
  )
}

/** Loading placeholders for pull request measurements. */
export const PrStatsSkeleton = () => (
  <div className="pr-stats-block">
    <dl className="pr-stats is-many" aria-busy="true" style={columns(LABELS.length)}>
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
