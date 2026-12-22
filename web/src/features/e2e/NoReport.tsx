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
const TITLE = 'No browser tests in this run'

type RunState = Pick<RunSummary, 'repo' | 'status' | 'conclusion'>

const namesText = (n: CoverageNote): string => {
  const shown = n.names.slice(0, NAMED)
  const more = n.count - shown.length
  return `${shown.join(', ')}${more > 0 ? ` and ${more} more` : ''}`
}

const endText = ({ status, conclusion }: RunState): string => {
  if (status !== 'completed') return 'The run is not over: a report shows up here once its job uploads it. '
  return conclusion === 'cancelled'
    ? 'The run was cancelled, so its browser tests may never have started. '
    : ''
}

const OtherNames = ({ note, end }: { note: CoverageNote; end: string }) => {
  const [picked, setPicked] = useState('')
  const name = note.names.includes(picked) ? picked : ''
  return (
    <div className="ge">
      <Empty title={TITLE}>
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

/** The Tests tab of a run without a browser test: how to upload a report, why the ones it has could not be read, or that no artifact is named like one. */
export const NoReport = ({ run, notes }: { run: RunState; notes: readonly CoverageNote[] }) => {
  const other = notes.find((n) => n.reason === 'other_names')
  const said = notes.map(coverageText).filter((t) => t !== null)
  const end = endText(run)
  return (
    <Cell id="e2e-none" title="Tests" size="fill">
      {other ? (
        <OtherNames note={other} end={end} />
      ) : said.length > 0 ? (
        <GuidedEmpty title="No test report could be read" why={said.join(' ')} action={setUpReports} />
      ) : (
        <GuidedEmpty
          title={TITLE}
          why={
            <>
              {end}
              Upload the Playwright blob report or the Cypress results of the run, and its tests, failures and
              screenshots show up here. Tests of other tools are ranked in{' '}
              <RouteLink to={href({ name: 'repo', repo: run.repo, tab: 'insights' })}>Insights</RouteLink>.
            </>
          }
          action={setUpReports}
        />
      )}
    </Cell>
  )
}
