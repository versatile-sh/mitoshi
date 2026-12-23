import { Badge, SeverityBadge } from '../../ui'
import { shortKey } from '../fleet/pick'
import type { PickItem } from '../fleet/PickList'
import { findingTitle } from '../run/insight'
import { readable, titleOf } from './explain'
import { impactOf } from './impact'
import { detectorNames, type Insight } from './types'

/** What names an insight in the address. */
export const insightPick = (i: Insight): string => shortKey(i.key)

const wordsOf = (i: Insight): Pick<PickItem, 'title' | 'note'> => {
  const check = detectorNames[i.detector] ?? i.detector
  const { job, step } = i.occurrence?.untrusted ?? {}
  return i.detector === 'REG001' && i.occurrence && job && step
    ? { title: readable(findingTitle(i.occurrence)), note: `${job} · ${check}` }
    : { title: titleOf(i), note: check }
}

/** An insight as a row of the list that opens it beside itself; a step that took longer has its job on the line below. */
export const insightItem = (i: Insight): PickItem => {
  const { value, unit } = impactOf(i)
  return {
    key: insightPick(i),
    ...wordsOf(i),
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
