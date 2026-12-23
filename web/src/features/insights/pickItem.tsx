import { Badge, SeverityBadge } from '../../ui'
import { shortKey } from '../fleet/pick'
import type { PickItem } from '../fleet/PickList'
import { titleOf } from './explain'
import { impactOf } from './impact'
import { detectorNames, type Insight } from './types'

/** What names an insight in the address. */
export const insightPick = (i: Insight): string => shortKey(i.key)

/** An insight as a row of the list that opens it beside itself. */
export const insightItem = (i: Insight): PickItem => {
  const { value, unit } = impactOf(i)
  return {
    key: insightPick(i),
    title: titleOf(i),
    note: detectorNames[i.detector] ?? i.detector,
    mark: (
      <span className="pick-marks">
        <SeverityBadge severity={i.severity} />
        {i.isNew ? <Badge tone="accent">new</Badge> : null}
      </span>
    ),
    figures: (
      <span>
        {value ? <b>{value}</b> : null} {unit}
      </span>
    ),
  }
}
