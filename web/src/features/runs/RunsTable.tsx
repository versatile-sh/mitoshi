import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { relative } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { useNearView } from '../../lib/useNearView'
import { isFailedItem } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'
import { Table, Th } from '../../ui'
import { lineKey, linesOf, runKey, systemsOf, type RunLine } from './fold'
import { rowOf, RunRow } from './RunRow'
import { UpdatesRow } from './UpdatesRow'
import '../run/parts.css'
import './runs.css'

type LineProps = {
  line: RunLine
  now: number
  showRepo: boolean
  open: boolean
  onToggle: (repo: string) => void
}

const Line = ({ line, now, showRepo, open, onToggle }: LineProps) => {
  if (line.kind === 'run')
    return <RunRow {...rowOf(line.run, now)} {...(showRepo ? { repo: line.run.repo } : {})} />
  const { repo, runs } = line
  const newest = runs[0]?.created_at ?? ''
  return (
    <>
      <UpdatesRow
        repo={repo}
        showRepo={showRepo}
        count={runs.length}
        systems={systemsOf(runs)}
        running={runs.filter((r) => r.status !== 'completed').length}
        failed={runs.filter(isFailedItem).length}
        at={newest}
        started={relative(newest, now)}
        open={open}
        onToggle={onToggle}
      />
      {open
        ? runs.map((r) => (
            <RunRow key={runKey(r)} {...rowOf(r, now)} {...(showRepo ? { repo } : {})} inside />
          ))
        : null}
    </>
  )
}

const Beyond = ({ count, onNear }: { count: number; onNear: () => void }) => {
  const row = useRef<HTMLTableRowElement>(null)
  const near = useNearView(row, false)
  useEffect(
    function askForMore() {
      if (near) onNear()
    },
    [near, onNear],
  )
  return (
    <tr
      ref={row}
      className="runs-beyond"
      aria-hidden="true"
      style={{ blockSize: `calc(${count} * var(--row))` }}
    >
      <td />
    </tr>
  )
}

type Props = {
  runs: readonly RunSummary[]
  showRepo?: boolean
  className?: string
  beyond?: number
  onMore?: () => void
}

/** Workflow runs, the updates of Dependabot in one repository as one line; `showRepo` adds the repository column for a list that spans repositories. Hand in the same array while nothing changed.
 * `beyond` is how many more there are than `runs`: their room is kept, and `onMore` hears when the reader comes near it. */
export const RunsTable = ({ runs, showRepo = false, className, beyond = 0, onMore }: Props) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set())
  const lines = useMemo(() => linesOf(runs), [runs])
  const { rows, waiting } = useFirstRows(lines, lineKey)
  const toggle = useCallback(
    (repo: string) =>
      setOpen((was) => new Set(was.has(repo) ? [...was].filter((r) => r !== repo) : [...was, repo])),
    [],
  )
  return (
    <Table
      className={['runs-table', showRepo ? 'has-repo' : '', className ?? ''].filter(Boolean).join(' ')}
      sticky
      stack="lines"
    >
      <thead>
        <tr>
          <Th tip="Title, workflow, branch, commit, who started it and on which event" className="col-main">
            Run
          </Th>
          {showRepo ? <Th className="col-repo">Repository</Th> : null}
          <Th num>Started</Th>
          <Th
            tip="How long the run took, or takes so far. The change is against the usual time of its workflow: the middle one of its earlier runs"
            num
          >
            Duration
          </Th>
          <Th tip="Jobs of the run. While it runs: how many of them are done" num>
            Jobs
          </Th>
          <Th
            tip="How many findings the run has, and the most severe one. A run is read when somebody opens it, so a dash can also mean that it was not read yet"
            num
          >
            Findings
          </Th>
        </tr>
      </thead>
      <tbody style={roomFor(waiting > 0 ? waiting + beyond : 0)}>
        {rows.map((line) => (
          <Line
            key={line.key}
            line={line}
            now={now}
            showRepo={showRepo}
            open={line.kind === 'updates' && open.has(line.repo)}
            onToggle={toggle}
          />
        ))}
        {waiting === 0 && beyond > 0 && onMore ? (
          <Beyond key={runs.length} count={beyond} onNear={onMore} />
        ) : null}
      </tbody>
    </Table>
  )
}
