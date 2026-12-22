import { useState } from 'react'
import { plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { Cell, CodeBlock, Empty, Picker } from '../../ui'
import { GuidedEmpty } from '../onboarding/empty'
import { globsText, notesText } from './derive'
import { setUpReports } from './parts'
import type { CoverageNote } from './types'

const NAMED = 3

type RunState = Pick<RunSummary, 'repo' | 'status' | 'conclusion'>

const titleText = (status: RunState['status'], sent: boolean): string => {
  if (!sent) return 'No test report in this run'
  return status === 'completed' ? 'No report of these tests' : 'No report has arrived yet'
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
    : 'The run was cancelled, so its tests may never have started. '
}

const OtherNames = ({ note, title, end }: { note: CoverageNote; title: string; end: string }) => {
  const [picked, setPicked] = useState('')
  const name = note.names.includes(picked) ? picked : ''
  return (
    <div className="ge">
      <Empty title={title}>
        {end}
        {note.count === 1
          ? `Its artifact ${namesText(note)} is not named like a test report, so it was not opened.`
          : `Its ${plural(note.count, 'artifact')} (${namesText(note)}) are not named like a test report, so they were not opened.`}
      </Empty>
      <div className="ge-action">
        <Picker
          label="Artifact that is a test report"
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
              Add its name to the configuration of Mitoshi, or upload it with test-results, junit, playwright
              or cypress in the name.
            </p>
            <CodeBlock code={globsText(note.patterns, name)} label="artifact names to read" />
          </>
        ) : null}
      </div>
    </div>
  )
}

/** The Tests tab of a run without a report: how to upload one, why the ones it has could not be read, or that no artifact is named like one. `sent` says that its jobs sent results of tests while they ran. */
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
  const said = notesText(notes)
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
            sent
              ? `${end}The results that came while it ran have no errors, steps or screenshots. Upload the report of the tests as an artifact, and they show up here.`
              : `${end}Upload the report of the tests as an artifact, whatever tool wrote it, and its tests and failures show up here. Those of Playwright and Cypress have steps and screenshots too.`
          }
          action={setUpReports}
        />
      )}
    </Cell>
  )
}
