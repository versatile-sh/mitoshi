import { useId, useState } from 'react'
import { plural } from '../../lib/format'
import { Badge, Icon, Table, Td, Th, Tip, Tooltip, type Tone } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Caret } from '../run/Caret'
import { amount, groupInfo, groupTitle, type GroupId, type TestGroup } from './compareDerive'
import type { ComparedTest, RunComparison } from './compareTypes'
import { outcomeLabel, suiteOf, titleOf } from './derive'
import { marksOf, OutcomeIcon, RowName, TestMarks, Took } from './parts'
import type { Outcome } from './types'

const SMALL = 10

const groupTone: Record<GroupId, Tone> = {
  new: 'danger',
  unknown: 'danger',
  flaky_new: 'warn',
  known: 'neutral',
  fixed: 'ok',
  flaky_known: 'neutral',
  flaky_unknown: 'warn',
  flaky_gone: 'neutral',
  added: 'neutral',
  removed: 'neutral',
  changed: 'neutral',
}

const ran = (o: Outcome | null): boolean => o !== null && o !== 'not_run' && o !== 'skipped'

const HereIcon = ({ test }: { test: ComparedTest }) =>
  test.outcome ? (
    <OutcomeIcon outcome={test.outcome} />
  ) : (
    <Tooltip title="Not in this run">
      {({ onPointerEnter, onPointerLeave }) => (
        <span
          className="status-icon tone-neutral"
          role="img"
          aria-label="Not in this run"
          onPointerEnter={onPointerEnter}
          onPointerLeave={onPointerLeave}
        >
          <Icon name="file-removed" />
        </span>
      )}
    </Tooltip>
  )

const markedTest = (t: ComparedTest, group: GroupId) => ({
  broken: t.broken,
  failure: t.failure === group ? null : t.failure,
  flaky_reasons: group.startsWith('flaky')
    ? t.flaky_reasons.filter((r) => r !== 'retry_in_run')
    : t.flaky_reasons,
  duplicate: false,
  expected: '',
  outcome: t.outcome ?? 'skipped',
})

const extras = (t: ComparedTest, group: GroupId): { label: string; tip: string }[] => [
  ...(t.added && group !== 'added' ? [{ label: 'Added', tip: 'The base has no test with this name.' }] : []),
  ...(t.spec_changed && group !== 'changed'
    ? [{ label: 'Spec changed', tip: 'The pull request changes the spec file of this test.' }]
    : []),
]

const Signs = ({ test, group }: { test: ComparedTest; group: GroupId }) => (
  <span className="e2e-signs">
    <TestMarks test={markedTest(test, group)} max={1} />
    {extras(test, group).map((x) => (
      <Badge key={x.label} tone="neutral" title={x.tip}>
        {x.label}
      </Badge>
    ))}
  </span>
)

const beforeText = (t: ComparedTest, group: GroupId): string =>
  t.base_outcome && (group === 'changed' || group === 'removed')
    ? `${outcomeLabel[t.base_outcome].toLowerCase()} before`
    : ''

type NameProps = { test: ComparedTest; to: string; signs?: string }

const ComparedName = ({ test: t, to, signs = '' }: NameProps) => (
  <span className="e2e-vs-name">
    <RowName
      to={to}
      lead={suiteOf(t)}
      sub={[signs, suiteOf(t), t.project].filter(Boolean).join(' · ')}
      tip={
        <span className="ln-tip">
          <span>{t.title_path.join(' › ')}</span>
          <span className="ln-tip-meta">{[t.spec, t.project].filter(Boolean).join(' · ')}</span>
          {t.error ? <span className="ln-tip-meta mono">{t.error}</span> : null}
        </span>
      }
    >
      {titleOf(t)}
    </RowName>
    {t.error ? <span className="e2e-vs-error clip mono">{t.error}</span> : null}
  </span>
)

const Before = ({ test: t }: { test: ComparedTest }) =>
  t.base_outcome === null ? (
    <>–</>
  ) : (
    <span className="e2e-vs-before">
      <OutcomeIcon outcome={t.base_outcome} />
      <span className="mono">{ran(t.base_outcome) ? <Took value={t.base_duration_ms} /> : '–'}</span>
    </span>
  )

const Pictures = ({ count }: { count: number }) =>
  count > 0 ? (
    <Tip tip={plural(count, 'screenshot or video', 'screenshots and videos')}>
      <Icon name="image" size={14} className="e2e-pictures" />
      <span className="visually-hidden">Has pictures</span>
    </Tip>
  ) : null

type RowProps = { test: ComparedTest; group: GroupId; to: string; pictures: number }

const ComparedRow = ({ test: t, group, to, pictures }: RowProps) => {
  const marks = [...marksOf(markedTest(t, group)), ...extras(t, group)].map((m) => m.label)
  return (
    <tr>
      <Td label="Test">
        <span className="dt-cell">
          <HereIcon test={t} />
          <ComparedName
            test={t}
            to={to}
            signs={[marks.join(', '), beforeText(t, group)].filter(Boolean).join(' · ')}
          />
          <Pictures count={pictures} />
        </span>
      </Td>
      <Td label="Flags" className="e2e-opt-signs">
        <Signs test={t} group={group} />
      </Td>
      <Td label="Project" className="e2e-opt-project">
        <ClipText className="ln-quiet">{t.project || '–'}</ClipText>
      </Td>
      <Td label="Before" className="col-num e2e-opt-attempts">
        <Before test={t} />
      </Td>
      <Td label="Duration" className="col-num mono">
        {ran(t.outcome) ? <Took value={t.duration_ms} /> : '–'}
      </Td>
    </tr>
  )
}

/** A list of a comparison with the rows that pass the filters; `kept` is null when no filter is set. */
export type ShownGroup = { list: TestGroup; kept: ComparedTest[] | null }

type GroupProps = {
  group: ShownGroup
  branch: Pick<RunComparison, 'base_branch'>
  to: (t: ComparedTest) => string
  pictures: (id: string) => number
}

/** Whether a list is longer than the rows that came with it. */
export const isCut = (list: Pick<TestGroup, 'count' | 'tests'>): boolean => list.count > list.tests.length

const OtherColumns = () => (
  <>
    <td className="e2e-opt-signs" />
    <td className="e2e-opt-project" />
    <td className="e2e-opt-attempts" />
  </>
)

const Group = ({ group: { list, kept }, branch, to, pictures }: GroupProps) => {
  const [chosen, setChosen] = useState<boolean | null>(null)
  const id = useId()
  const rows = kept ?? list.tests
  const open = chosen ?? (list.id === 'new' || rows.length <= SMALL)
  return (
    <>
      <tbody>
        <tr className="dt-group">
          <td colSpan={2}>
            <button
              type="button"
              className="e2e-vs-fold row-link"
              aria-expanded={open}
              aria-controls={id}
              onClick={() => setChosen(!open)}
            >
              <Caret open={open} />
              <span className="e2e-vs-head">
                <span>{groupTitle[list.id]}</span>
                <Badge tone={groupTone[list.id]}>
                  {kept ? `${rows.length} of ${amount(list)}` : amount(list)}
                </Badge>
                <span className="e2e-vs-info">{groupInfo(list.id, branch)}</span>
              </span>
            </button>
          </td>
          <OtherColumns />
        </tr>
      </tbody>
      <tbody id={id} hidden={!open}>
        {open ? (
          <>
            {rows.map((t) => (
              <ComparedRow key={t.id} test={t} group={list.id} to={to(t)} pictures={pictures(t.id)} />
            ))}
            {isCut(list) ? (
              <tr className="e2e-vs-cut">
                <td colSpan={2}>
                  {kept
                    ? `The filters look at the first ${list.tests.length} of ${list.count}.`
                    : `The first ${list.tests.length} of ${list.count} are listed.`}
                </td>
                <OtherColumns />
              </tr>
            ) : null}
          </>
        ) : null}
      </tbody>
    </>
  )
}

/** The lists of a comparison one under the other, each folded behind its title and count; the whole row of a test opens it, and `pictures` counts the screenshots and videos it has in this run. */
export const CompareRows = ({
  groups,
  ...rest
}: { groups: readonly ShownGroup[] } & Omit<GroupProps, 'group'>) => (
  <Table className="ln-table e2e-table" label="Tests of this run against the base" sticky>
    <thead>
      <tr>
        <Th>Test</Th>
        <Th className="e2e-w-signs e2e-opt-signs">Flags</Th>
        <Th className="e2e-w-project e2e-opt-project">Project</Th>
        <Th
          num
          className="e2e-w-num e2e-opt-attempts"
          tip="The result and the time of the test in the base run."
        >
          Before
        </Th>
        <Th num className="e2e-w-num">
          Duration
        </Th>
      </tr>
    </thead>
    {groups.map((g) => (
      <Group key={g.list.id} group={g} {...rest} />
    ))}
  </Table>
)
