import { useState } from 'react'
import { Badge, Button, Table, Td, Th, Tooltip } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { plural } from '../../lib/format'
import { causeKey, causesInPage, firstRows } from './causesInPage'
import { causeParts } from './causeText'
import {
  isAside,
  keptText,
  ms,
  notRunText,
  specVerdict,
  totalsText,
  type Cause,
  type SpecRow,
} from './derive'
import {
  AgeBadge,
  Missing,
  OutcomeIcon,
  PicturesMark,
  ResultBar,
  RowName,
  TestMarks,
  TestName,
  Took,
  marksOf,
  usePaged,
  useRowLimit,
} from './parts'
import { placesOf, type Places } from './places'
import { capital, commonLead, fullReportFor, stackName, stackOf, unitHead, unitOf } from './stacks'
import type { E2ERun, E2ETest, FailureAge, Framework } from './types'

type Tool = Pick<E2ERun, 'framework' | 'limited'>

/** `tools` are the ones whose tests a list can hold; with several each row names its own. */
type Linked = { to: (t: E2ETest) => string; tools: readonly Tool[] }

const REST = 'Filter the list, or save all of it as CSV.'

const ran = (t: E2ETest): boolean => t.outcome !== 'not_run' && t.outcome !== 'skipped'

const whyNoAttempts = (tools: readonly Tool[], framework: Framework): string => {
  const tool = tools.find((x) => x.framework === framework)
  return tool ? fullReportFor(tool) : 'The report does not carry this.'
}

type RowProps = {
  test: E2ETest
  places: Places
  attempts: boolean
  cause?: { age: FailureAge | null }
} & Linked

const TestRow = ({ test: t, places, attempts, cause, to, tools }: RowProps) => {
  const marked = cause && t.failure === cause.age ? { ...t, failure: null } : t
  return (
    <tr>
      <Td label="Test">
        <span className="dt-cell">
          <OutcomeIcon outcome={t.outcome} quiet={t.outcome === 'failed' && isAside(t)} />
          <TestName
            test={t}
            to={to(t)}
            place={places.text(t)}
            meta={[tools.length > 1 ? stackName(t.framework) : '', t.spec, t.project, ...t.tags]
              .filter(Boolean)
              .join(' · ')}
            signs={marksOf(marked)
              .map((m) => m.label)
              .join(', ')}
          />
          <PicturesMark count={t.pictures} />
        </span>
      </Td>
      <Td label="Flags" className="e2e-opt-signs">
        <span className="e2e-signs">
          <TestMarks test={marked} max={2} />
        </span>
      </Td>
      <Td label={places.head} className="e2e-opt-project">
        <ClipText className="ln-quiet" tip={places.whole(t)}>
          {places.text(t) || '–'}
        </ClipText>
      </Td>
      {attempts ? (
        <Td label="Attempts" className="col-num mono e2e-opt-attempts">
          {!ran(t) ? (
            '–'
          ) : t.retries === null ? (
            <Missing how={whyNoAttempts(tools, t.framework)} />
          ) : (
            t.retries + 1
          )}
        </Td>
      ) : null}
      <Td label="Duration" className="col-num mono">
        {ran(t) ? <Took value={t.duration_ms} /> : '–'}
      </Td>
    </tr>
  )
}

const Head = ({ places, attempts }: Pick<RowProps, 'places' | 'attempts'>) => (
  <thead>
    <tr>
      <Th>Test</Th>
      <Th className="e2e-w-signs e2e-opt-signs">Flags</Th>
      <Th className={`${places.wide ? 'e2e-w-place' : 'e2e-w-project'} e2e-opt-project`}>{places.head}</Th>
      {attempts ? (
        <Th num className="e2e-w-num e2e-opt-attempts">
          Attempts
        </Th>
      ) : null}
      <Th num className="e2e-w-num">
        Duration
      </Th>
    </tr>
  </thead>
)

const nameOf = ({ framework }: Tool): Framework => framework

/** Tests as one-line rows, worst first; the whole row opens the test. `total` is how many there are when `tests` has only the first of them, and the attempts have a column where a report tells them. */
export const TestRows = ({
  tests,
  total = tests.length,
  ...link
}: { tests: readonly E2ETest[]; total?: number } & Linked) => {
  const { limit, more } = useRowLimit(total, REST)
  const places = placesOf(link.tools.map(nameOf), tests)
  const attempts = tests.some((t) => t.retries !== null)
  return (
    <>
      <Table className="ln-table e2e-table" label="Tests of this run" sticky>
        <Head places={places} attempts={attempts} />
        <tbody>
          {tests.slice(0, limit).map((t) => (
            <TestRow key={t.id} test={t} places={places} attempts={attempts} {...link} />
          ))}
        </tbody>
      </Table>
      {more}
    </>
  )
}

const CauseName = ({ message }: { message: string }) => {
  const { name, about } = causeParts(message)
  return (
    <Tooltip title={<span className="e2e-tip-text">{message}</span>}>
      {(bind) => (
        <span {...bind} tabIndex={0} className="clip e2e-cause-text mono">
          <span>{name}</span>
          {about ? <span className="e2e-cause-about ln-quiet"> {about}</span> : null}
        </span>
      )}
    </Tooltip>
  )
}

/** The causes of a run, each with the tests it broke under it, so one mistake reads as one entry; a cause with many tests shows the first ones. */
export const CauseRows = ({ causes, ...link }: { causes: readonly Cause[] } & Linked) => {
  const [whole, setWhole] = useState<ReadonlySet<string>>(new Set())
  const { parts, rows } = causesInPage(causes, whole)
  const { limit, more } = useRowLimit(rows, REST)
  const places = placesOf(
    link.tools.map(nameOf),
    causes.flatMap((c) => c.tests),
  )
  return (
    <>
      <Table className="ln-table e2e-table" label="Failure causes and the tests they broke" sticky>
        <Head places={places} attempts={false} />
        {firstRows(parts, limit).map(({ cause: c, tests, left }) => (
          <tbody key={causeKey(c)}>
            <tr className="dt-group">
              <td colSpan={2}>
                <span className="e2e-cause">
                  <CauseName message={c.message || 'Failed without an error message'} />
                  <span className="e2e-signs">
                    {c.age ? <AgeBadge age={c.age} /> : null}
                    <Badge tone="neutral">{plural(c.tests.length + c.more, 'test')}</Badge>
                  </span>
                </span>
              </td>
              <td className="e2e-opt-signs" />
              <td className="e2e-opt-project" />
            </tr>
            {tests.map((t) => (
              <TestRow key={t.id} test={t} places={places} attempts={false} cause={c} {...link} />
            ))}
            {left === 0 && c.more > 0 ? (
              <tr>
                <td colSpan={2} className="muted">
                  {plural(c.more, 'more test')} with this error {c.more === 1 ? 'is' : 'are'} not listed: the
                  run is too big.
                </td>
                <td className="e2e-opt-signs" />
                <td className="e2e-opt-project" />
              </tr>
            ) : null}
            {left > 0 ? (
              <tr>
                <td colSpan={2}>
                  <Button variant="ghost" onClick={() => setWhole(new Set([...whole, causeKey(c)]))}>
                    Show {left} more tests
                  </Button>
                </td>
                <td className="e2e-opt-signs" />
                <td className="e2e-opt-project" />
              </tr>
            ) : null}
          </tbody>
        ))}
      </Table>
      {more}
    </>
  )
}

type SpecRowProps = {
  spec: SpecRow
  tools: readonly Framework[]
  lead: string
  owner: string | null
  to: (path: string) => string
}

const ownerOf = (s: SpecRow, tools: readonly Framework[]): string =>
  [tools.length > 1 ? stackName(s.framework) : '', s.projects.filter(Boolean).join(', ')]
    .filter(Boolean)
    .join(' · ')

const SpecFile = ({ spec: s, tools, lead, owner, to }: SpecRowProps) => {
  const why = notRunText(s)
  const kept = keptText(s)
  const empty = why !== null && s.totals.tests === 0
  const said = [empty ? '' : totalsText(s.totals), why, kept].filter(Boolean).join('. ')
  return (
    <tr>
      <Td label={unitHead(tools)}>
        <span className="dt-cell">
          <OutcomeIcon outcome={specVerdict(s)} />
          <RowName
            to={empty ? null : to(s.path)}
            {...(lead ? { lead, path: true } : {})}
            {...(kept ? { trail: kept } : {})}
            sub={[tools.length > 1 ? stackName(s.framework) : '', said].filter(Boolean).join(' · ')}
            tip={
              <span className="ln-tip">
                <span>{s.path}</span>
                <span className="ln-tip-meta">{said}</span>
              </span>
            }
          >
            {s.path.slice(lead.length)}
          </RowName>
        </span>
      </Td>
      <Td label="Result" className="e2e-opt-project">
        {empty ? <ClipText className="ln-quiet">{why}</ClipText> : <ResultBar totals={s.totals} />}
      </Td>
      {owner ? (
        <Td label={owner} className="e2e-opt-signs">
          <ClipText className="ln-quiet">{ownerOf(s, tools) || '–'}</ClipText>
        </Td>
      ) : null}
      <Td label="Tests" className="col-num mono e2e-opt-attempts">
        {empty ? '–' : s.totals.tests}
      </Td>
      <Td label="Duration" className="col-num mono">
        {empty ? '–' : ms(s.duration_ms)}
      </Td>
    </tr>
  )
}

const isFile = (id: Framework): boolean => ['spec', 'file'].includes(stackOf(id).unit)

const leadsOf = (specs: readonly SpecRow[], tools: readonly Framework[]): ReadonlyMap<Framework, string> =>
  new Map(
    tools.map((id) => [
      id,
      isFile(id)
        ? ''
        : commonLead(
            id,
            specs.filter((s) => s.framework === id).map((s) => s.path),
          ),
    ]),
  )

type SpecRowsProps = Pick<SpecRowProps, 'tools' | 'to'> & { specs: readonly SpecRow[] }

/** What holds the tests of a run, by the word of its tool: specs, files, packages or classes, worst first. A row opens its tests, and one that never started says why. */
export const SpecRows = ({ specs, tools, to }: SpecRowsProps) => {
  const { shown, more } = usePaged(specs, REST)
  const { unit, units } = unitOf(tools)
  const leads = leadsOf(specs, tools)
  const owner =
    tools.length > 1 ? 'Stack' : specs.some((s) => s.projects.some((p) => p !== '')) ? 'Projects' : null
  return (
    <>
      <Table className="ln-table e2e-table" label={`${capital(units)} of this run`} sticky>
        <thead>
          <tr>
            <Th>{unitHead(tools)}</Th>
            <Th className="e2e-w-result e2e-opt-project">Result</Th>
            {owner ? <Th className="e2e-w-projects e2e-opt-signs">{owner}</Th> : null}
            <Th num className="e2e-w-num e2e-opt-attempts">
              Tests
            </Th>
            <Th
              num
              className="e2e-w-num"
              tip={`The time of every attempt in the ${unit}, added up${owner === 'Projects' ? ' over its projects' : ''}.`}
            >
              Duration
            </Th>
          </tr>
        </thead>
        <tbody>
          {shown.map((s) => (
            <SpecFile
              key={`${s.framework} ${s.path}`}
              spec={s}
              tools={tools}
              lead={leads.get(s.framework) ?? ''}
              owner={owner}
              to={to}
            />
          ))}
        </tbody>
      </Table>
      {more}
    </>
  )
}
