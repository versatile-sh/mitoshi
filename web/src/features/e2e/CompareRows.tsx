import { useId, useState } from 'react'
import { count } from '../../lib/format'
import { Badge, Button, Icon, Table, Td, Th, Tooltip, type Tone } from '../../ui'
import { Caret } from '../run/Caret'
import { amount, baseOf, groupInfo, groupTitle, type GroupId, type TestGroup } from './compareDerive'
import type { ComparedTest, RunComparison } from './compareTypes'
import { outcomeLabel, suiteOf } from './derive'
import { marksOf, OutcomeIcon, PicturesMark, RowGo, TestLine, TestMarks, Took } from './parts'
import { placesOf, type Places } from './places'
import type { Framework, Outcome } from './types'

const SMALL = 10
const STEP = 25
const MOST = 300

const groupTone: Record<GroupId, Tone> = {
  new: 'danger',
  unknown: 'danger',
  flaky_new: 'warn',
  known: 'neutral',
  quarantined: 'neutral',
  fixed: 'ok',
  flaky_known: 'neutral',
  flaky_unknown: 'warn',
  flaky_gone: 'neutral',
  added: 'neutral',
  removed: 'neutral',
  changed: 'neutral',
}

const ran = (o: Outcome | null): boolean => o !== null && o !== 'not_run' && o !== 'skipped'

const HereIcon = ({ test, quiet }: { test: ComparedTest; quiet: boolean }) =>
  test.outcome ? (
    <OutcomeIcon outcome={test.outcome} quiet={quiet} />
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
  failure: t.failure === group || (t.failure === 'unknown' && group === 'added') ? null : t.failure,
  flaky_reasons: group.startsWith('flaky')
    ? t.flaky_reasons.filter((r) => r !== 'retry_in_run')
    : t.flaky_reasons,
  duplicate: false,
  expected: '',
  outcome: t.outcome ?? 'skipped',
  from_attempt: t.from_attempt,
  quarantine: group === 'quarantined' && !t.quarantine?.expired ? null : t.quarantine,
})

const extras = (t: ComparedTest, group: GroupId): { label: string; tip: string }[] => [
  ...(t.added && group !== 'added' ? [{ label: 'Added', tip: 'The base has no test with this name.' }] : []),
  ...(t.spec_changed && group !== 'changed'
    ? [{ label: 'File changed', tip: 'The pull request changes the file of this test.' }]
    : []),
]

const MARKS = 1

const beforeText = (t: ComparedTest, group: GroupId): string =>
  t.base_outcome && (group === 'changed' || group === 'removed')
    ? `${outcomeLabel[t.base_outcome].toLowerCase()} before`
    : ''

type RowProps = {
  test: ComparedTest
  group: GroupId
  to: string
  open: boolean
  pictures: number
  places: Places
  base: string
}

const ComparedRow = ({ test: t, group, to, open, pictures, places, base }: RowProps) => {
  const marked = markedTest(t, group)
  const more = extras(t, group)
  return (
    <tr className={open ? 'e2e-row-test is-open' : 'e2e-row-test'}>
      <Td label="Test">
        <span className="e2e-row-name">
          <HereIcon test={t} quiet={group === 'quarantined'} />
          <TestLine
            test={t}
            to={to}
            current={open}
            place={[suiteOf(t), places.text(t), beforeText(t, group)].filter(Boolean).join(' · ')}
            meta={[
              t.spec,
              t.project,
              ...marksOf(marked, base)
                .slice(MARKS)
                .map((m) => m.label),
            ]
              .filter(Boolean)
              .join(' · ')}
            error={t.error}
          >
            <span className="e2e-signs">
              <TestMarks test={marked} base={base} max={MARKS} />
              {more.map((x) => (
                <Badge key={x.label} tone="neutral" title={x.tip}>
                  {x.label}
                </Badge>
              ))}
            </span>
            <PicturesMark count={pictures} />
          </TestLine>
          <RowGo />
        </span>
      </Td>
      <Td label="Duration" className="col-num mono">
        {ran(t.outcome) ? <Took value={t.duration_ms} /> : '–'}
      </Td>
    </tr>
  )
}

/** A list of a comparison with the rows that pass the filters; `kept` is null when no filter is set. */
export type ShownGroup = { list: TestGroup; kept: ComparedTest[] | null }

const rowsOf = ({ list, kept }: ShownGroup): readonly ComparedTest[] => kept ?? list.tests

const sizeAtFirst = (g: ShownGroup): number => (g.list.id === 'new' || rowsOf(g).length <= SMALL ? STEP : 0)

type GroupProps = {
  group: ShownGroup
  size: number
  room: number
  onSize: (size: number) => void
  branch: Pick<RunComparison, 'base_branch' | 'runs'>
  places: Places
  to: (t: ComparedTest) => string
  shown: string | undefined
  pictures: (id: string) => number
}

/** Whether a list is longer than the rows that came with it. */
export const isCut = (list: Pick<TestGroup, 'count' | 'tests'>): boolean => list.count > list.tests.length

const Rest = ({
  group: { list, kept },
  size,
  room,
  onSize,
}: Omit<GroupProps, 'branch' | 'places' | 'to' | 'shown' | 'pictures'>) => {
  const left = (kept ?? list.tests).length - size
  const next = Math.min(STEP, left)
  if (left <= 0 && !isCut(list)) return null
  return (
    <tr className="e2e-vs-cut">
      <td colSpan={2}>
        <div className="e2e-vs-rest">
          {left <= 0 ? null : next <= room ? (
            <Button variant="ghost" onClick={() => onSize(size + STEP)}>
              Show {next} more of {count(left)}
            </Button>
          ) : (
            <span>Fold another list to see {count(left)} more.</span>
          )}
          {isCut(list) ? (
            <span>
              {kept
                ? `The filters look at the first ${count(list.tests.length)} of ${count(list.count)}.`
                : `Only the first ${count(list.tests.length)} of ${count(list.count)} can be listed.`}
            </span>
          ) : null}
        </div>
      </td>
    </tr>
  )
}

const Group = ({ branch, places, to, shown, pictures, ...paged }: GroupProps) => {
  const { group, size, onSize } = paged
  const { list, kept } = group
  const id = useId()
  const rows = rowsOf(group)
  const open = size > 0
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
              onClick={() => onSize(open ? 0 : STEP)}
            >
              <Caret open={open} />
              <span className="e2e-vs-head">
                <span>{groupTitle[list.id]}</span>
                <Badge tone={groupTone[list.id]}>
                  {kept ? `${count(rows.length)} of ` : ''}
                  {list.partial ? (
                    <>
                      <span aria-hidden>{count(list.count)}+</span>
                      <span className="visually-hidden">{amount(list)}</span>
                    </>
                  ) : (
                    count(list.count)
                  )}
                </Badge>
                <span className="e2e-vs-info">{groupInfo(list.id, branch)}</span>
              </span>
            </button>
          </td>
        </tr>
      </tbody>
      <tbody id={id} hidden={!open}>
        {open ? (
          <>
            {rows.slice(0, size).map((t) => (
              <ComparedRow
                key={t.id}
                test={t}
                group={list.id}
                to={to(t)}
                open={t.id === shown && t.outcome !== null}
                pictures={pictures(t.id)}
                places={places}
                base={baseOf(branch, t.framework)}
              />
            ))}
            <Rest {...paged} />
          </>
        ) : null}
      </tbody>
    </>
  )
}

/** The lists of a comparison one under the other, each folded behind its title and count and shown a step at a time; the whole row of a test opens it, and `pictures` counts the screenshots and videos it has in this run. */
export const CompareRows = ({
  groups,
  tools,
  ...rest
}: { groups: readonly ShownGroup[]; tools: readonly Framework[] } & Pick<
  GroupProps,
  'branch' | 'to' | 'shown' | 'pictures'
>) => {
  const places = placesOf(
    tools,
    groups.flatMap((g) => g.list.tests),
  )
  const [asked, setAsked] = useState<Partial<Record<GroupId, number>>>({})
  const sizeOf = (g: ShownGroup): number => asked[g.list.id] ?? sizeAtFirst(g)
  const drawn = groups.reduce((n, g) => n + Math.min(rowsOf(g).length, sizeOf(g)), 0)
  return (
    <Table className="ln-table e2e-table" label="Tests of this run against the base">
      <colgroup>
        <col />
        <col className="e2e-w-none" />
      </colgroup>
      <thead className="visually-hidden">
        <tr>
          <Th>Test</Th>
          <Th num>Duration</Th>
        </tr>
      </thead>
      {groups.map((g) => (
        <Group
          key={g.list.id}
          group={g}
          size={sizeOf(g)}
          room={MOST - drawn}
          places={places}
          onSize={(size) => setAsked((was) => ({ ...was, [g.list.id]: size }))}
          {...rest}
        />
      ))}
    </Table>
  )
}
