import { useMemo } from 'react'
import { TimeSeries } from '../../lib/chart'
import { Cell } from '../../ui'
import type { PanelSize } from '../performance/ViewBody'
import type { Delivery } from './delivery'

const DAY_S = 86_400

/** Deploys over the range, good and failed, beside the time a change took to reach its users. */
export const DeliveryCharts = ({ data, size }: { data: Delivery; size: PanelSize }) => {
  const { axis, step, deploys, lead } = useMemo(() => {
    const ms = data.slotS * 1000
    const from = Date.parse(data.slots[0]?.at ?? data.since)
    return {
      step: ms,
      axis: { from, to: from + ms * Math.max(1, data.slots.length) },
      deploys: [
        {
          key: 'bad',
          label: 'Failed',
          color: 'var(--failure)',
          values: data.slots.map((s) => s.bad),
          total: String(data.now.failures),
        },
        {
          key: 'good',
          label: 'Good',
          color: 'var(--chart-passed)',
          values: data.slots.map((s) => s.good),
          total: String(data.now.finished - data.now.failures),
        },
      ],
      lead: [
        {
          key: 'lead',
          label: 'Usual lead time',
          color: 'var(--viz-1)',
          values: data.slots.map((s) => s.lead),
        },
      ],
    }
  }, [data])
  const every = data.slotS > DAY_S ? 'week' : 'day'
  return (
    <>
      <Cell
        id="delivery-deploys"
        title={`Deploys by ${every}`}
        size={size}
        info="Deploys by when they ended. Failed ones are those that ended with an error, were rolled back or carried a change that was reverted."
        data={data.slots}
      >
        <TimeSeries
          label={`Deploys by ${every}, good and failed`}
          axis={axis}
          size={step}
          form="stack"
          kind="count"
          series={deploys}
        />
      </Cell>
      <Cell
        id="delivery-lead-time"
        title={`Lead time by ${every}`}
        size={size}
        info={`How long half of the changes deployed each ${every} took at most, from their first commit. A ${every} without a deployed change has no bar.`}
        data={data.slots}
      >
        <TimeSeries
          label={`Usual lead time of the changes deployed each ${every}`}
          axis={axis}
          size={step}
          form="bars"
          kind="seconds"
          series={lead}
        />
      </Cell>
    </>
  )
}
