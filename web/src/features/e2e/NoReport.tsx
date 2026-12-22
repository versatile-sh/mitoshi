import { useState } from 'react'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { Cell, CodeBlock, Empty, Picker, RouteLink } from '../../ui'
import { GuidedEmpty } from '../onboarding/empty'
import { coverageText, globsText } from './derive'
import { setUpReports } from './parts'
import type { CoverageNote } from './types'

const NAMED = 3

type RunState = Pick<RunSummary, 'repo' | 'status' | 'conclusion'>

const titleText = (status: RunState['status'], sent: boolean): string => {
  if (!sent) return 'No browser tests in this run'
  return status === 'completed' ? 'No report of these browser tests' : 'No report has arrived yet'
}

const namesText = (n: CoverageNote): string => {
  const shown = n.names.slice(0, NAMED)
  const more = n.count - shown.length
  return `${shown.join(', ')}${more > 0 ? ` and ${more} more` : ''}`
}

const endText = ({ status, conclusion }: RunState, sent: boolean): string => {
  if (status !== 'completed') return 'The run is not over: a report shows up here once its job uploads it. '
  if (conclusion !== 'cancelled') return ''
  return sent
    ? 'The run was cancelled, so its jobs may not have uploaded a report. '
    : 'The run was cancelled, so its browser tests may never have started. '
}

const OtherNames = ({ note, title, end }: { note: CoverageNote; title: string; end: string }) => {
  const [picked, setPicked] = useState('')
  const name = note.names.includes(picked) ? picked : ''
  return (
    <div className="ge">
      <Empty title={title}>
        {end}
        {note.count === 1
          ? `Its artifact ${namesText(note)} is not named like a Playwright or Cypress report, so it was not opened.`
          : `Its ${plural(note.count, 'artifact')} (${namesText(note)}) are not named like a Playwright or Cypress report, so they were not opened.`}
      </Empty>
      <div className="ge-action">
        <Picker
          label="Artifact that is a browser test report"
          triggerClassName="chip-btn"
          trigger={
            name ? (
              <>
                <span className="chip-key">Report</span>
                <span className="chip-value">{name}</span>
              </>
            ) : (
              <span className="chip-key">One of them is a report</span>
            )
          }
          options={note.names.map((n) => ({ value: n, text: n }))}
          value={name}
          onSelect={setPicked}
        />
        {name ? (
          <>
            <p className="ge-how">
              Add its name to the configuration of Mitoshi, or upload it with playwright or cypress in the
              name.
            </p>
            <CodeBlock code={globsText(note.patterns, name)} label="artifact names to read" />
          </>
        ) : null}
      </div>
    </div>
  )
}

/** The Tests tab of a run without a browser test: how to upload a report, why the ones it has could not be read, or that no artifact is named like one. `sent` says that its jobs sent results of browser tests while they ran. */
export const NoReport = ({
  run,
  notes,
  sent = false,
}: {
  run: RunState
  notes: readonly CoverageNote[]
  sent?: boolean
}) => {
  const other = notes.find((n) => n.reason === 'other_names')
  const said = notes.map(coverageText).filter((t) => t !== null)
  const title = titleText(run.status, sent)
  const end = endText(run, sent)
  return (
    <Cell id="e2e-none" title="Tests" size="fill">
      {other ? (
        <OtherNames note={other} title={title} end={end} />
      ) : said.length > 0 ? (
        <GuidedEmpty title="No test report could be read" why={said.join(' ')} action={setUpReports} />
      ) : (
        <GuidedEmpty
          title={title}
          why={
            sent ? (
              `${end}The results that came while it ran have no errors, steps or screenshots. Upload the Playwright blob report or the Cypress results of the run, and they show up here.`
            ) : (
              <>
                {end}
                Upload the Playwright blob report or the Cypress results of the run, and its tests, failures
                and screenshots show up here. Tests of other tools are ranked in{' '}
                <RouteLink to={href({ name: 'repo', repo: run.repo, tab: 'insights' })}>Insights</RouteLink>.
              </>
            )
          }
          action={setUpReports}
        />
      )}
    </Cell>
  )
}
