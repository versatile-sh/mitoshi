import { useState } from 'react'
import { Badge, Button, Icon, Table, Td, Th, Tip, Tooltip } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { plural } from '../../lib/format'
import { causesInPage, firstRows } from './causesInPage'
import { causeParts } from './causeText'
import { keptText, ms, notRunText, specVerdict, totalsText, type Cause, type SpecRow } from './derive'
import {
  AgeBadge,
  Missing,
  OutcomeIcon,
  ResultBar,
  RowName,
  TestMarks,
  TestName,
  Took,
  fullReportFor,
  marksOf,
  usePaged,
  useRowLimit,
} from './parts'
import type { E2ERun, E2ETest, FailureAge } from './types'

type Linked = { to: (t: E2ETest) => string; run: Pick<E2ERun, 'framework' | 'limited'> }

const REST = 'Filter the list, or save all of it as CSV.'

const ran = (t: E2ETest): boolean => t.outcome !== 'not_run' && t.outcome !== 'skipped'

type RowProps = { test: E2ETest; cause?: { age: FailureAge | null } } & Linked

const TestRow = ({ test: t, cause, to, run }: RowProps) => {
  const marked = cause && t.failure === cause.age ? { ...t, failure: null } : t
  return (
    <tr>
      <Td label="Test">
        <span className="dt-cell">
          <OutcomeIcon outcome={t.outcome} />
          <TestName
            test={t}
            to={to(t)}
            meta={[t.spec, t.project, ...t.tags].filter(Boolean).join(' · ')}
            signs={marksOf(marked)
              .map((m) => m.label)
              .join(', ')}
          />
          {t.pictures > 0 ? (
            <Tip tip={plural(t.pictures, 'screenshot or video', 'screenshots and videos')}>
              <Icon name="image" size={14} className="e2e-pictures" />
              <span className="visually-hidden">Has pictures</span>
            </Tip>
          ) : null}
        </span>
      </Td>
      <Td label="Flags" className="e2e-opt-signs">
        <span className="e2e-signs">
          <TestMarks test={marked} max={2} />
        </span>
      </Td>
      <Td label="Project" className="e2e-opt-project">
        <ClipText className="ln-quiet">{t.project || '–'}</ClipText>
      </Td>
      {cause ? null : (
        <Td label="Attempts" className="col-num mono e2e-opt-attempts">
          {!ran(t) ? '–' : t.retries === null ? <Missing how={fullReportFor(run)} /> : t.retries + 1}
        </Td>
      )}
      <Td label="Duration" className="col-num mono">
        {ran(t) ? <Took value={t.duration_ms} /> : '–'}
      </Td>
    </tr>
  )
}

const Head = ({ brief = false }: { brief?: boolean }) => (
  <thead>
    <tr>
      <Th>Test</Th>
      <Th className="e2e-w-signs e2e-opt-signs">Flags</Th>
      <Th className="e2e-w-project e2e-opt-project">Project</Th>
      {brief ? null : (
        <Th num className="e2e-w-num e2e-opt-attempts">
          Attempts
        </Th>
      )}
      <Th num className="e2e-w-num">
        Duration
      </Th>
    </tr>
  </thead>
)

/** Tests as one-line rows, worst first; the whole row opens the test. */
export const TestRows = ({ tests, ...link }: { tests: readonly E2ETest[] } & Linked) => {
  const { shown, more } = usePaged(tests, REST)
  return (
    <>
      <Table className="ln-table e2e-table" label="Tests of this run" sticky>
        <Head />
        <tbody>
          {shown.map((t) => (
            <TestRow key={t.id} test={t} {...link} />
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
  return (
    <>
      <Table className="ln-table e2e-table" label="Failure causes and the tests they broke" sticky>
        <Head brief />
        {firstRows(parts, limit).map(({ cause: c, tests, left }) => (
          <tbody key={c.id || 'none'}>
            <tr className="dt-group">
              <td colSpan={2}>
                <span className="e2e-cause">
                  <CauseName message={c.message || 'Failed without an error message'} />
                  <span className="e2e-signs">
                    {c.age ? <AgeBadge age={c.age} /> : null}
                    <Badge tone="neutral">{plural(c.tests.length, 'test')}</Badge>
                  </span>
                </span>
              </td>
              <td className="e2e-opt-signs" />
              <td className="e2e-opt-project" />
            </tr>
            {tests.map((t) => (
              <TestRow key={t.id} test={t} cause={c} {...link} />
            ))}
            {left > 0 ? (
              <tr>
                <td colSpan={2}>
                  <Button variant="ghost" onClick={() => setWhole(new Set([...whole, c.id]))}>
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

type SpecRowProps = { spec: SpecRow; to: (path: string) => string }

const SpecFile = ({ spec: s, to }: SpecRowProps) => {
  const why = notRunText(s)
  const kept = keptText(s)
  const empty = why !== null && s.totals.tests === 0
  const said = [empty ? '' : totalsText(s.totals), why, kept].filter(Boolean).join('. ')
  return (
    <tr>
      <Td label="Spec">
        <span className="dt-cell">
          <OutcomeIcon outcome={specVerdict(s)} />
          <RowName
            to={empty ? null : to(s.path)}
            {...(kept ? { trail: kept } : {})}
            sub={said}
            tip={
              <span className="ln-tip">
                <span>{s.path}</span>
                <span className="ln-tip-meta">{said}</span>
              </span>
            }
          >
            {s.path}
          </RowName>
        </span>
      </Td>
      <Td label="Result" className="e2e-opt-project">
        {empty ? <ClipText className="ln-quiet">{why}</ClipText> : <ResultBar totals={s.totals} />}
      </Td>
      <Td label="Projects" className="e2e-opt-signs">
        <ClipText className="ln-quiet">{s.projects.filter(Boolean).join(', ') || '–'}</ClipText>
      </Td>
      <Td label="Tests" className="col-num mono e2e-opt-attempts">
        {empty ? '–' : s.totals.tests}
      </Td>
      <Td label="Duration" className="col-num mono">
        {empty ? '–' : ms(s.duration_ms)}
      </Td>
    </tr>
  )
}

/** The spec files of a run, worst first; a row opens the tests of that spec, and one that never started says why. */
export const SpecRows = ({ specs, to }: { specs: readonly SpecRow[]; to: (path: string) => string }) => {
  const { shown, more } = usePaged(specs, REST)
  return (
    <>
      <Table className="ln-table e2e-table" label="Spec files of this run" sticky>
        <thead>
          <tr>
            <Th>Spec</Th>
            <Th className="e2e-w-result e2e-opt-project">Result</Th>
            <Th className="e2e-w-projects e2e-opt-signs">Projects</Th>
            <Th num className="e2e-w-num e2e-opt-attempts">
              Tests
            </Th>
            <Th
              num
              className="e2e-w-num"
              tip="The time of every attempt in the file, added up over its projects."
            >
              Duration
            </Th>
          </tr>
        </thead>
        <tbody>
          {shown.map((s) => (
            <SpecFile key={s.path} spec={s} to={to} />
          ))}
        </tbody>
      </Table>
      {more}
    </>
  )
}
