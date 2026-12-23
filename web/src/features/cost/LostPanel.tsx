import { href } from '../../app/route'
import { microUsd, plural } from '../../lib/format'
import { Cell, Meter, RouteLink, Skeleton, Tip } from '../../ui'
import type { PanelSize } from '../performance/ViewBody'
import { bps } from './derive'
import { noJobRead, type CostWindow } from './window'

const reasons = [
  {
    key: 'rounding',
    title: 'Rounding up',
    why: 'GitHub bills each job up to a full minute, so fewer and longer jobs lose less.',
  },
  {
    key: 'reruns',
    title: 'Jobs that ran again',
    why: 'They were started again after the first attempt of their run.',
  },
  { key: 'cancelled', title: 'Cancelled runs', why: 'Their jobs had started when the run was cancelled.' },
] as const

export type LostPanelProps = { data: CostWindow | undefined; first: boolean; size: PanelSize }

/** The money that bought nothing, by why. */
export const LostPanel = ({ data, first, size }: LostPanelProps) => {
  const unread = data !== undefined && noJobRead(data)
  return (
    <Cell
      id="cost-lost-rows"
      title="Where money is lost"
      size={size}
      info="A job counts in one row only: a job that ran again is not counted again under cancelled runs or rounding."
      data={data?.lost}
      actions={<RouteLink to={href({ name: 'tuning', tab: 'waste' })}>See the waste</RouteLink>}
    >
      {first || !data ? (
        <Skeleton lines={4} />
      ) : (
        <ul className="cost-lost">
          {reasons.map(({ key, title, why }) => {
            const p = data.lost[key]
            return (
              <li key={key}>
                <span className="cost-lost-head">
                  <Tip tip={why} align="start">
                    {title}
                  </Tip>
                  <span className="mono">{unread ? 'n/a' : microUsd(p.micros)}</span>
                </span>
                <Meter label={`${title}, share of the cost`} value={p.shareBps / 100} tone="warn" />
                <span className="pf-note">
                  {p.jobs > 0
                    ? `${bps(p.micros > 0 ? Math.max(1, p.shareBps) : 0)} of the cost, ${plural(p.jobs, 'job')}`
                    : unread
                      ? 'No job was read yet'
                      : 'None in this range'}
                </span>
              </li>
            )
          })}
        </ul>
      )}
    </Cell>
  )
}
