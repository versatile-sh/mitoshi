import type { FlakyList } from '../../app/route'
import { plural } from '../../lib/format'
import { skippedText } from '../../model/skipped'
import { Empty, Meter } from '../../ui'
import { openHelp } from '../help/helpStore'
import { docsAction, GuidedEmpty, type EmptyAction } from '../onboarding/empty'
import { FORMATS, noneText } from './coverage'
import './flaky.css'
import type { FlakyCoverage } from './types'

const aboutReports: EmptyAction = {
  kind: 'button',
  label: 'How test reports are read',
  onClick: () => openHelp({ view: 'guide', guide: '14-concepts', anchor: 'test-ranking-from-junit-reports' }),
}

const Scanning = ({ coverage: c }: { coverage: FlakyCoverage }) => (
  <div className="fk-scan" role="status">
    <Meter
      value={c.runs_considered > 0 ? (100 * c.runs_scanned) / c.runs_considered : 0}
      label="Runs read for test reports"
      indeterminate={c.runs_considered === 0}
    />
    <p className="muted">Reading the reports of the runs. {plural(c.pending ?? 0, 'run')} still loading.</p>
  </div>
)

const NoReports = ({ coverage: { globs, skipped } }: { coverage: FlakyCoverage }) =>
  skipped.length > 0 ? (
    <GuidedEmpty
      title="No test report could be used"
      why={`The runs have test reports, but each one was left out: ${skippedText(skipped)}. This page reads ${FORMATS}.`}
      action={docsAction('CONFIG.md', 'Configure the test reports', '#tests')}
    />
  ) : (
    <GuidedEmpty
      title="No test report found"
      why={
        <>
          Flaky tests are found in the test reports of the runs. Upload one with{' '}
          <span className="mono">actions/upload-artifact</span> under a name that matches{' '}
          <span className="mono">{globs.join(', ') || '*junit*'}</span>.
        </>
      }
      action={docsAction('CONFIG.md', 'Configure the artifact names', '#tests')}
    />
  )

type NoFlakyProps = { list: FlakyList; coverage: FlakyCoverage; onRetry: () => void }

/** Why a list of flaky tests is empty: nothing is flaky or set aside, the runs are still being read, or none of them left a report that could be read. */
export const NoFlaky = ({ list, coverage: c, onRetry }: NoFlakyProps) => {
  if (list === 'quarantined')
    return (
      <Empty title="No test is quarantined">
        A test that is set aside keeps running and its failures count for nothing. Set one aside from its
        history.
      </Empty>
    )
  if ((c.pending ?? 0) > 0) return <Scanning coverage={c} />
  if (c.runs_with_reports > 0)
    return <GuidedEmpty title="No flaky test found" why={noneText(c)} action={aboutReports} />
  return c.runs_failed > 0 ? (
    <GuidedEmpty
      title="Some runs could not be read"
      why="No test report could be read yet. Ask again before you change how your runs upload them."
      action={{ kind: 'button', label: 'Read them again', onClick: onRetry }}
    />
  ) : (
    <NoReports coverage={c} />
  )
}
