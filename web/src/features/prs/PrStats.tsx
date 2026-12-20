import { useId, type CSSProperties, type ReactNode } from 'react'
import { duration, plural, usd } from '../../lib/format'
import { CopyButton, Delta, Icon, Skeleton, Tip } from '../../ui'
import type { BaseDelta } from './baseline'
import type { StatCell, StatKey } from './derive'
import { samplerPrompt } from './samplerPrompt'

const columns = (n: number): CSSProperties => ({ ['--stat-n' as string]: n })

const span = (n: number): CSSProperties => ({ ['--k' as string]: n })

const LABELS = ['Wall time', 'Queue', 'Runner time', 'Billed', 'CPU', 'Memory peak', 'Disk I/O']

const PLACEHOLDER: Record<StatKey, { value: string; detail: string | null }> = {
  wall: { value: '00m 00s', detail: null },
  queue: { value: '00m 00s', detail: null },
  runner: { value: '0h 00m', detail: null },
  billed: { value: '000 min', detail: '$0.00' },
  cpu: { value: '00%', detail: 'p95 00%' },
  memory: { value: '00 GB', detail: '00% of total' },
  disk: { value: '0.0 GB read', detail: '0.0 GB written' },
}

const list = (names: readonly string[]): string =>
  names.length < 2 ? (names[0] ?? '') : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`

const SAMPLER_LINE = 'Add the sampler step to collect resource usage.'
const LATER_LINE = 'Measurements appear after the latest runs are processed.'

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

const LockedStats = ({ cells, repo }: { cells: StatCell[]; repo: string }) => {
  const titleId = useId()
  const names = cells.map((cell) => cell.label)
  const resources = cells.filter((cell) => cell.group === 'resource').map((cell) => cell.label)
  const sampled = resources.length > 0
  return (
    <div className="pr-stats-locked" style={span(cells.length)}>
      <dl className="pr-stats-set pr-stats-ghost" aria-hidden>
        {cells.map((cell) => {
          const ghost = PLACEHOLDER[cell.key]
          return (
            <div key={cell.key} className="pr-stat">
              <dt className="pr-stat-label">{cell.label}</dt>
              <dd className="pr-stat-value">{ghost.value}</dd>
              <dd className="pr-stat-detail mono">{ghost.detail ?? ' '}</dd>
            </div>
          )
        })}
      </dl>
      <div className="pr-stats-lock" role="group" aria-labelledby={titleId}>
        <p id={titleId} className="pr-lock-title">
          <Icon name="info" size={14} />
          Telemetry unavailable
        </p>
        {sampled ? (
          <CopyButton
            text={() => samplerPrompt(repo, resources)}
            subject="for AI"
            label="Copy for AI"
            className="pr-lock-copy"
          />
        ) : null}
        <p className="pr-lock-missing">{list(names)}</p>
        <p className="pr-lock-hint">{sampled ? SAMPLER_LINE : LATER_LINE}</p>
      </div>
    </div>
  )
}

/** The pull request measurements, the wall time and cost against the base branch, and every field that has no telemetry as a dimmed placeholder under one card that says what is missing and copies a prompt for an AI agent to add the sampler. */
export const PrStats = ({
  cells,
  delta,
  repo,
}: {
  cells: StatCell[]
  delta: BaseDelta | null
  repo: string
}) => {
  const available = cells.filter((cell) => !cell.quiet)
  const missing = cells.filter((cell) => cell.quiet)
  return (
    <div className="pr-stats-block">
      <div className={cells.length > 4 ? 'pr-stats is-many' : 'pr-stats'} style={columns(cells.length)}>
        {available.length > 0 ? (
          <dl className="pr-stats-set" style={span(available.length)}>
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
          </dl>
        ) : null}
        {missing.length > 0 ? <LockedStats cells={missing} repo={repo} /> : null}
      </div>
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
