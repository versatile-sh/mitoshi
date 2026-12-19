import { duration } from '../../lib/format'
import { Cell, Meter } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { detectorNames, type DetectorGroup } from './types'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

export const SavingsPanel = ({ groups }: { groups: DetectorGroup[] }) => {
  const rows = groups.filter((g) => g.seconds > 0)
  const top = Math.max(1, ...rows.map((g) => g.seconds))
  return (
    <Cell
      id="insights-savings"
      body="list"
      scroll
      title="Savings by detector"
      info="The time each detector says a fix would save, summed over its findings in the range. Bars are relative to the largest. Savings of different detectors can overlap, so read each bar alone and do not add them up."
      data={rows.map((g) => ({ detector: g.detector, saves_s: g.seconds, findings: g.count }))}
    >
      {rows.length === 0 ? (
        <GuidedEmpty
          title="No time savings reported"
          why="No finding carries a savings estimate yet."
          action={docsAction('DIAGNOSIS.md', 'Read how savings are estimated')}
        />
      ) : (
        <ul className="insights-bars">
          {rows.map((g) => (
            <li key={g.detector} className="insights-bar">
              <span className="insights-bar-name">
                <span className="mono">{g.detector}</span>
                <ClipText className="muted">{detectorNames[g.detector] ?? ''}</ClipText>
              </span>
              <Meter
                label={`${g.detector} could save ${duration(g.seconds)}`}
                value={(100 * g.seconds) / top}
              />
              <span className="mono insights-bar-value">{duration(g.seconds)}</span>
            </li>
          ))}
        </ul>
      )}
    </Cell>
  )
}
