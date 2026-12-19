import { plural } from '../../lib/format'
import { Cell, Donut, ShareStack } from '../../ui'
import { flakyShares } from './derive'
import type { FlakyReport } from './types'

/** The flaky tests of a report split by flip rate as a donut and by quarantine state as a bar; nothing when none is flaky. */
export const FlakyShares = ({ report }: { report: Pick<FlakyReport, 'tests' | 'quarantined'> }) => {
  const shares = flakyShares(report)
  const flaky = shares.states.reduce((sum, s) => sum + s.value, 0)
  if (flaky === 0) return null
  return (
    <Cell
      id="flaky-shares"
      body="chart"
      size="s"
      title="Flaky tests by flip rate"
      info="How often each flaky test flipped on a commit: failed and passed on the same sha. The bar below splits them into active and quarantined. A suite that never flipped is stable and is not counted here."
      meta={plural(flaky, 'test')}
      data={[...shares.bands, ...shares.states].map((s) => ({ group: s.key, tests: s.value }))}
    >
      <div className="fk-shares">
        <Donut data={shares.bands} label="Flaky tests by flip rate" unit="tests" />
        <ShareStack data={shares.states} label="Flaky tests by quarantine state" />
      </div>
    </Cell>
  )
}
