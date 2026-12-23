import { href, type FlakyList } from '../../app/route'
import { count } from '../../lib/format'
import { Cell } from '../../ui'
import { testKey } from './derive'
import { aboutFlaky, flakyLabels, FlakyRows } from './FlakyRows'
import { NoFlaky } from './NoFlaky'
import type { FlakyReport } from './types'

const ids: Record<FlakyList, string> = { flaky: 'flaky', quarantined: 'flaky-quarantined' }

type FlakyPanelProps = { list: FlakyList; report: FlakyReport; repo: string; onRetry: () => void }

/** The flaky tests, or the ones that are set aside, in a panel that stands alone; a row opens the test beside its list. */
export const FlakyPanel = ({ list, report, repo, onRetry }: FlakyPanelProps) => {
  const tests = list === 'flaky' ? report.tests : report.quarantined
  const label = `${flakyLabels[list]} tests`
  return (
    <Cell id={ids[list]} size="fill" body="list" scroll title={label} info={aboutFlaky[list]}>
      {tests.length === 0 ? (
        <NoFlaky list={list} coverage={report.coverage} onRetry={onRetry} />
      ) : (
        <FlakyRows
          tests={tests}
          list={list}
          label={label}
          fleet={!repo}
          to={(t) => href({ name: 'flaky', tab: list, ...(repo ? { only: repo } : {}), open: testKey(t) })}
          open={undefined}
          note={{ count: count(tests.length) }}
        />
      )}
    </Cell>
  )
}
