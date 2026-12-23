import type { ReactNode } from 'react'
import { duration, plural, usd } from '../../lib/format'
import { Delta, Stat, StatGrid, Tip } from '../../ui'
import type { BaseDelta } from './baseline'
import type { PullFigure } from './derive'

const Versus = ({ pct, base, tip }: { pct: number; base: string; tip: string }) => (
  <Tip tip={tip}>
    <span className="pr-vs">
      <Delta pct={pct} steady />
      vs {base}
    </span>
  </Tip>
)

const againstBase = (key: PullFigure['key'], delta: BaseDelta | null): ReactNode => {
  if (!delta) return null
  if (key === 'wall') {
    const names = delta.workflows.map((w) => w.workflow).join(', ')
    const samples = Math.max(...delta.workflows.map((w) => w.samples))
    return (
      <Versus
        pct={delta.pct}
        base={delta.base}
        tip={`${duration(delta.head_s)} here against ${duration(delta.base_s)} on ${delta.base}: the median of up to ${plural(samples, 'successful run')} of ${names} there`}
      />
    )
  }
  if (key !== 'cost' || !delta.cost) return null
  const { head, base, pct } = delta.cost
  return (
    <Versus
      pct={pct}
      base={delta.base}
      tip={`${usd(head)} here against ${usd(base)} for the same workflows on ${delta.base}`}
    />
  )
}

/** What the runs of the latest commit took, the wall time and the cost against the base branch. */
export const PrStats = ({ figures, delta }: { figures: PullFigure[]; delta: BaseDelta | null }) =>
  figures.length === 0 ? null : (
    <StatGrid>
      {figures.map(({ key, label, value, sub, hint }) => (
        <Stat
          key={key}
          id={`pr-${key}`}
          title={label}
          info={hint}
          value={value}
          sub={againstBase(key, delta) ?? sub}
        />
      ))}
    </StatGrid>
  )

const WAITING = ['Wall time', 'Queue', 'Runner time']

/** The same row while the pull request loads. */
export const PrStatsSkeleton = () => (
  <StatGrid>
    {WAITING.map((label) => (
      <Stat key={label} id={`pr-wait-${label}`} title={label} info="" sub={'\u00a0'} />
    ))}
  </StatGrid>
)
