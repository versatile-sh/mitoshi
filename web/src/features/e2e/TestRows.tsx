import { useState } from 'react'
import type { RunKey } from '../../api/api'
import { plural } from '../../lib/format'
import { Badge, Button, ErrorState, Icon, Skeleton, Table, Td, Th, Tooltip } from '../../ui'
import { causeKey, causesInPage, firstRows } from './causesInPage'
import { causeParts } from './causeText'
import {
  isAside,
  keptText,
  ms,
  notRunText,
  specVerdict,
  totalsText,
  worstTests,
  type Cause,
  type SpecRow,
} from './derive'
import { useE2eRunTestsQuery } from './e2eApi'
import {
  AgeBadge,
  marksOf,
  OutcomeIcon,
  PicturesMark,
  ResultBar,
  RowGo,
  RowTip,
  TestLine,
  TestMarks,
  Took,
  usePaged,
  useRowLimit,
} from './parts'
import { placesOf, type Places } from './places'
import { capital, commonLead, stackName, stackOf, unitHead, unitOf } from './stacks'
import type { E2ERun, E2ETest, FailureAge, Framework } from './types'

type Tool = Pick<E2ERun, 'framework' | 'limited'>

/** `tools` are the ones whose tests a list can hold; with several each row names its own. `open` is the test on screen beside the list, and `base` the branch that the failures were compared with. */
type Listed = {
  to: (t: E2ETest) => string
  tools: readonly Tool[]
  open?: string | undefined
  base?: string
}

const REST = 'Filter the list, or save all of it as CSV.'
const MARKS = 2

const ran = (t: E2ETest): boolean => t.outcome !== 'not_run' && t.outcome !== 'skipped'

const nameOf = ({ framework }: Tool): Framework => framework

const attemptsText = (t: E2ETest): string => (t.retries ? plural(t.retries + 1, 'attempt') : '')

/** What is true of every test of a list, such as a matrix that runs each one on several machines, is told once above it and not on each row. */
const plainOf = (tests: readonly E2ETest[]): ((t: E2ETest) => E2ETest) => {
  const many = tests.length > 1
  const doubled = many && tests.every((t) => t.duplicate)
  const kept = many && tests.every((t) => t.from_attempt)
  return (t) => ({
    ...t,
    ...(doubled ? { duplicate: false } : {}),
    ...(kept ? { from_attempt: 0 } : {}),
  })
}

type RowProps = {
  test: E2ETest
  places: Places
  error?: string | undefined
  age?: FailureAge | null
} & Listed

const TestRow = ({ test: t, places, error, age = null, to, tools, open, base = '' }: RowProps) => {
  const marked = age !== null && t.failure === age ? { ...t, failure: null } : t
  const suite = t.title_path.slice(0, -1).join(' › ')
  return (
    <tr className={t.id === open ? 'e2e-row-test is-open' : 'e2e-row-test'}>
      <Td label="Test">
        <span className="e2e-row-name">
          <OutcomeIcon outcome={t.outcome} quiet={t.outcome === 'failed' && isAside(t)} />
          <TestLine
            test={t}
            to={to(t)}
            current={t.id === open}
            place={[suite, places.text(t), attemptsText(t)].filter(Boolean).join(' · ')}
            meta={[
              tools.length > 1 ? stackName(t.framework) : '',
              t.spec,
              t.project,
              ...t.tags,
              ...marksOf(marked, base)
                .slice(MARKS)
                .map((m) => m.label),
            ]
              .filter(Boolean)
              .join(' · ')}
            {...(error === undefined ? {} : { error })}
          >
            <span className="e2e-signs">
              <TestMarks test={marked} base={base} max={MARKS} />
            </span>
            <PicturesMark count={t.pictures} />
          </TestLine>
          <RowGo />
        </span>
      </Td>
      <Td label="Duration" className="col-num mono">
        {ran(t) ? <Took value={t.duration_ms} /> : '–'}
      </Td>
    </tr>
  )
}

const Head = () => (
  <thead className="visually-hidden">
    <tr>
      <Th>Test</Th>
      <Th num>Duration</Th>
    </tr>
  </thead>
)

const Columns = () => (
  <colgroup>
    <col />
    <col className="e2e-w-none" />
  </colgroup>
)

/** Tests as rows, worst first; the whole row opens the test. `total` is how many there are when `tests` has only the first of them. */
export const TestRows = ({
  tests,
  total = tests.length,
  ...link
}: { tests: readonly E2ETest[]; total?: number } & Listed) => {
  const { limit, more } = useRowLimit(total, REST)
  const places = placesOf(link.tools.map(nameOf), tests)
  const plain = plainOf(tests)
  return (
    <>
      <Table className="ln-table e2e-table" label="Tests of this run">
        <Columns />
        <Head />
        <tbody>
          {tests.slice(0, limit).map((t) => (
            <TestRow key={t.id} test={plain(t)} places={places} {...link} />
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
        <span {...bind} tabIndex={0} className="e2e-cause-text mono">
          <span className="e2e-cause-name">{name}</span>
          {about ? <span className="clip ln-quiet">{about}</span> : null}
        </span>
      )}
    </Tooltip>
  )
}

const NO_MESSAGE = 'Failed without an error message'

/** The causes of a run: a cause with one test is that test with its error under it, and one with many is the error of the first with the tests it broke under it, each with its own text where that differs. */
export const CauseRows = ({ causes, ...link }: { causes: readonly Cause[] } & Listed) => {
  const [whole, setWhole] = useState<ReadonlySet<string>>(new Set())
  const { parts, rows } = causesInPage(causes, whole)
  const { limit, more } = useRowLimit(rows, REST)
  const all = causes.flatMap((c) => c.tests)
  const places = placesOf(link.tools.map(nameOf), all)
  const plain = plainOf(all)
  return (
    <>
      <Table className="ln-table e2e-table" label="Failure causes and the tests they broke">
        <Columns />
        <Head />
        {firstRows(parts, limit).map(({ cause: c, tests, left }) => {
          const size = c.tests.length + c.more
          const shared = size > 1
          return (
            <tbody key={causeKey(c)} className={shared ? 'e2e-cause-group' : undefined}>
              {shared ? (
                <tr className="dt-group">
                  <td colSpan={2}>
                    <span className="e2e-cause">
                      <CauseName message={c.message || NO_MESSAGE} />
                      <span className="e2e-signs">
                        {c.age ? <AgeBadge age={c.age} base={link.base ?? ''} /> : null}
                        <Badge tone="neutral">{plural(size, 'test')}</Badge>
                      </span>
                    </span>
                  </td>
                </tr>
              ) : null}
              {tests.map((t) => (
                <TestRow
                  key={t.id}
                  test={plain(t)}
                  places={places}
                  {...(shared ? { age: c.age, error: c.own[t.id] } : { error: c.message || NO_MESSAGE })}
                  {...link}
                />
              ))}
              {left === 0 && c.more > 0 ? (
                <tr>
                  <td colSpan={2} className="muted">
                    {plural(c.more, 'more test')} with this error {c.more === 1 ? 'is' : 'are'} not listed:
                    the run is too big.
                  </td>
                </tr>
              ) : null}
              {left > 0 ? (
                <tr>
                  <td colSpan={2}>
                    <Button variant="ghost" onClick={() => setWhole(new Set([...whole, causeKey(c)]))}>
                      Show {left} more tests
                    </Button>
                  </td>
                </tr>
              ) : null}
            </tbody>
          )
        })}
      </Table>
      {more}
    </>
  )
}

/** Where the tests of one file come from: the report on the page, or the server for a run too big to have them all here. */
export type SpecSource =
  | { cut: false; tests: readonly E2ETest[] }
  | { cut: true; run: RunKey; query: Record<string, string | string[]> }

const specKey = (s: SpecRow): string => `${s.framework} ${s.path}`

type InsideProps = { places: Places; plain: (t: E2ETest) => E2ETest } & Listed

const Inside = ({ tests, total, ...row }: { tests: readonly E2ETest[]; total: number } & InsideProps) => {
  const { limit, more } = useRowLimit(total, REST)
  return (
    <>
      {tests.slice(0, limit).map((t) => (
        <TestRow key={t.id} test={row.plain(t)} {...row} />
      ))}
      {more ? (
        <tr>
          <td colSpan={2}>{more}</td>
        </tr>
      ) : null}
    </>
  )
}

const Asked = ({
  run,
  query,
  spec,
  ...row
}: Extract<SpecSource, { cut: true }> & { spec: SpecRow } & InsideProps) => {
  const { currentData, isError, error, refetch } = useE2eRunTestsQuery({
    ...run,
    ...query,
    framework: spec.framework,
    spec: [spec.path],
    limit: 100,
  })
  if (currentData) return <Inside tests={currentData.tests} total={currentData.tests.length} {...row} />
  return (
    <tr>
      <td colSpan={2}>
        {isError ? <ErrorState error={error} onRetry={() => void refetch()} /> : <Skeleton lines={3} />}
      </td>
    </tr>
  )
}

type SpecGroupProps = {
  spec: SpecRow
  lead: string
  shown: boolean
  onToggle: () => void
  source: SpecSource
  row: InsideProps
}

const ownerOf = (s: SpecRow, tools: readonly Tool[]): string =>
  [tools.length > 1 ? stackName(s.framework) : '', s.projects.filter(Boolean).join(', ')]
    .filter(Boolean)
    .join(' · ')

const SpecGroup = ({ spec: s, lead, shown, onToggle, source, row }: SpecGroupProps) => {
  const why = notRunText(s)
  const kept = keptText(s)
  const empty = why !== null && s.totals.tests === 0
  const said = [empty ? '' : totalsText(s.totals), why, kept].filter(Boolean).join('. ')
  const under = [ownerOf(s, row.tools), empty ? why : '', kept ?? ''].filter(Boolean).join(' · ')
  const name = (
    <span className="e2e-line">
      <span className="e2e-line-top">
        <span className="ln-name clip">{s.path.slice(lead.length)}</span>
      </span>
      {under ? (
        <span className="e2e-line-place">
          <span className="clip">{under}</span>
        </span>
      ) : null}
    </span>
  )
  const inside =
    source.cut || !shown
      ? []
      : worstTests(source.tests.filter((t) => t.framework === s.framework && t.spec === s.path))
  const label = (
    <>
      <OutcomeIcon outcome={specVerdict(s)} />
      {name}
      {empty ? null : <ResultBar totals={s.totals} quiet />}
    </>
  )
  return (
    <tbody>
      <tr className="e2e-row-spec">
        <Td label={unitHead(row.tools.map(nameOf))}>
          <RowTip
            tip={
              <span className="ln-tip">
                <span>{s.path}</span>
                <span className="ln-tip-meta">{said}</span>
              </span>
            }
          >
            {(bind) =>
              empty ? (
                <span className="e2e-row-name" tabIndex={0} {...bind}>
                  <span className="e2e-row-caret" />
                  {label}
                </span>
              ) : (
                <button
                  type="button"
                  className="e2e-row-name row-link"
                  aria-expanded={shown}
                  onClick={onToggle}
                  {...bind}
                >
                  <Icon
                    name="chevron-down"
                    size={14}
                    className={shown ? 'row-caret' : 'row-caret is-closed'}
                  />
                  {label}
                </button>
              )
            }
          </RowTip>
        </Td>
        <Td label="Duration" className="col-num mono">
          {empty ? '–' : ms(s.duration_ms)}
        </Td>
      </tr>
      {!shown || empty ? null : source.cut ? (
        <Asked {...source} spec={s} {...row} />
      ) : (
        <Inside tests={inside} total={inside.length} {...row} />
      )}
    </tbody>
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

type SpecRowsProps = { specs: readonly SpecRow[]; source: SpecSource; narrowed: boolean } & Listed

const FEW = 8

/** What holds the tests of a run, by the word of its tool: specs, files, packages or classes, worst first. A row opens its tests under it; the first is open, and so are the few that are left after a filter. */
export const SpecRows = ({ specs, source, narrowed, ...link }: SpecRowsProps) => {
  const ids = link.tools.map(nameOf)
  const { shown, more } = usePaged(specs, REST)
  const [turned, setTurned] = useState<ReadonlySet<string>>(new Set())
  const { unit, units } = unitOf(ids)
  const leads = leadsOf(specs, ids)
  const opens = (at: number): boolean => (narrowed ? specs.length <= FEW : at === 0)
  const listed = source.cut ? [] : source.tests
  const row: InsideProps = {
    ...link,
    plain: plainOf(listed),
    places: { ...placesOf(ids, listed), text: (t) => t.project },
  }
  return (
    <>
      <Table className="ln-table e2e-table" label={`${capital(units)} of this run`}>
        <Columns />
        <thead className="visually-hidden">
          <tr>
            <Th>{capital(unit)}</Th>
            <Th num>Duration</Th>
          </tr>
        </thead>
        {shown.map((s, at) => {
          const key = specKey(s)
          const usual = opens(at)
          return (
            <SpecGroup
              key={key}
              spec={s}
              lead={leads.get(s.framework) ?? ''}
              shown={turned.has(key) ? !usual : usual}
              onToggle={() => {
                const next = new Set(turned)
                if (!next.delete(key)) next.add(key)
                setTurned(next)
              }}
              source={source}
              row={row}
            />
          )
        })}
      </Table>
      {more}
    </>
  )
}
