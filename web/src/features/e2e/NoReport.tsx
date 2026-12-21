import { useState } from 'react'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { Cell, CodeBlock, Empty, Picker, RouteLink } from '../../ui'
import { GuidedEmpty } from '../onboarding/empty'
import { coverageText, globsText } from './derive'
import { setUpReports } from './parts'
import type { CoverageNote } from './types'

const namesText = (n: CoverageNote): string => {
  const more = n.count - n.names.length
  return `${n.names.join(', ')}${more > 0 ? ` and ${more} more` : ''}`
}

const OtherNames = ({ note }: { note: CoverageNote }) => {
  const [picked, setPicked] = useState('')
  const name = note.names.includes(picked) ? picked : (note.names[0] ?? '')
  return (
    <div className="ge">
      <Empty title="No artifact is named like a test report">
        {note.count === 1
          ? `The only artifact of this run, ${namesText(note)}, does not have a name that is read.`
          : `This run has ${plural(note.count, 'artifact')} and none has a name that is read: ${namesText(note)}.`}{' '}
        Give the upload a name with playwright or cypress in it, or add the name you have to the configuration
        of Mitoshi.
      </Empty>
      <div className="ge-action">
        {note.names.length > 1 ? (
          <Picker
            label="Artifact with the report"
            triggerClassName="chip-btn"
            trigger={
              <>
                <span className="chip-key">Artifact with the report</span>
                <span className="chip-value">{name}</span>
              </>
            }
            options={note.names.map((n) => ({ value: n, text: n }))}
            value={name}
            onSelect={setPicked}
          />
        ) : null}
        <CodeBlock code={globsText(note.patterns, name)} label="artifact names to read" />
      </div>
    </div>
  )
}

/** The Tests tab of a run without a browser test: how to upload a report, why the ones it has could not be read, or that no artifact has a name that is read. */
export const NoReport = ({ repo, notes }: { repo: string; notes: readonly CoverageNote[] }) => {
  const other = notes.find((n) => n.reason === 'other_names')
  const said = notes.map(coverageText).filter((t) => t !== null)
  return (
    <Cell id="e2e-none" title="Tests" size="fill">
      {other ? (
        <OtherNames note={other} />
      ) : said.length > 0 ? (
        <GuidedEmpty title="No test report could be read" why={said.join(' ')} action={setUpReports} />
      ) : (
        <GuidedEmpty
          title="No browser test report in this run"
          why={
            <>
              Upload the Playwright blob report or the Cypress results of the run, and its tests, failures and
              screenshots show up here. Tests of other tools are ranked in{' '}
              <RouteLink to={href({ name: 'repo', repo, tab: 'insights' })}>Insights</RouteLink>.
            </>
          }
          action={setUpReports}
        />
      )}
    </Cell>
  )
}
