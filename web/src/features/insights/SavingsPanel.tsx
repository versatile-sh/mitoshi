import { RankBars } from '../../lib/chart'
import { Cell } from '../../ui'
import { detectorNames, type DetectorGroup } from './types'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

export const SavingsPanel = ({ groups }: { groups: DetectorGroup[] }) => {
  const rows = groups.filter((g) => g.seconds > 0)
  return (
    <Cell
      id="insights-savings"
      body="list"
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
        <RankBars
          label="Savings by detector"
          kind="seconds"
          rows={rows.map((g) => ({
            id: g.detector,
            label: detectorNames[g.detector] ?? g.detector,
            value: g.seconds,
          }))}
        />
      )}
    </Cell>
  )
}
