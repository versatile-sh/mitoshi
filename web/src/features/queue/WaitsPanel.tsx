import { useMemo } from 'react'
import { href } from '../../app/route'
import { exact } from '../../lib/chart/forms/exact'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { duration, plural } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import type { QueueRepo, QueueReport } from '../../model/types'
import { Badge, Cell, ClipLink, Meter, RepoName, Segmented, Skeleton, Table, Td, Th } from '../../ui'
import { NothingFound } from '../performance/NothingFound'
import { readSampled, seenJobs } from '../performance/reads'
import { targetName, verdictOf } from './plan'
import { kindName, LATE_S, readLine, skippedLine, type LabelWait } from './waits'
import './queue.css'

/** What the list of waits is grouped by. */
export type WaitsBy = 'label' | 'repository'

const groupings: { value: WaitsBy; label: string }[] = [
  { value: 'label', label: 'Runner' },
  { value: 'repository', label: 'Repository' },
]

const Wait = ({ p95, top }: { p95: number; top: number }) => (
  <span className="queue-wait">
    <Meter
      label={`The slowest 5% waited ${duration(p95)} or more`}
      value={(100 * p95) / top}
      tone={p95 >= LATE_S ? 'warn' : 'neutral'}
    />
    <span className={p95 >= LATE_S ? 'mono is-late' : 'mono'}>{duration(p95)}</span>
  </span>
)

const Heads = ({ name }: { name: string }) => (
  <>
    <th scope="col">{name}</th>
    <Th num className="queue-opt">
      Jobs
    </Th>
    <Th num className="queue-opt" tip="Half of the jobs waited this long or less.">
      Usual
    </Th>
    <Th className="queue-p95" tip="5 of 100 jobs waited this long or longer. The bars share one scale.">
      Slowest 5%
    </Th>
  </>
)

type LabelRowsProps = {
  waits: readonly LabelWait[]
  target: number
  picked?: string | undefined
  hrefOf: (label: string) => string
}

const LabelRows = ({ waits, target, picked, hrefOf }: LabelRowsProps) => {
  const top = Math.max(1, ...waits.map((w) => w.group.wait_p95_s))
  return (
    <Table label="Wait by runner, the longest first" className="queue-waits" sticky>
      <thead>
        <tr>
          <Heads name="Runner" />
          <Th
            tip={`So that 95 of 100 jobs start within ${targetName(target)}. An empty cell is a runner with too few jobs to say.`}
          >
            More machines needed
          </Th>
        </tr>
      </thead>
      <tbody>
        {waits.map(({ group: g, capacity }) => {
          const verdict = capacity ? verdictOf(capacity, target) : null
          return (
            <tr key={g.label}>
              <Td className="queue-name">
                <span>
                  <ClipLink
                    className="dt-name row-link queue-pick"
                    to={hrefOf(g.label)}
                    current={g.label === picked}
                    tip={g.label}
                  >
                    {g.label}
                  </ClipLink>
                  <span className="queue-kind clip">{kindName(g.kind)}</span>
                </span>
              </Td>
              <Td className="col-num mono queue-opt">{exact('count', g.jobs)}</Td>
              <Td className="col-num mono queue-opt">{duration(g.wait_p50_s)}</Td>
              <Td className="queue-p95">
                <Wait p95={g.wait_p95_s} top={top} />
              </Td>
              <Td>
                {!verdict ? null : verdict.tone === 'warn' ? (
                  <Badge tone="warn">{verdict.text}</Badge>
                ) : (
                  <span className="muted">{verdict.text}</span>
                )}
              </Td>
            </tr>
          )
        })}
      </tbody>
    </Table>
  )
}

const repoKey = (r: QueueRepo): string => r.repo

const RepoRows = ({ repos }: { repos: readonly QueueRepo[] }) => {
  const sorted = useMemo(() => repos.toSorted((a, b) => b.wait_p95_s - a.wait_p95_s), [repos])
  const top = Math.max(1, sorted[0]?.wait_p95_s ?? 0)
  const { rows, waiting } = useFirstRows(sorted, repoKey)
  return (
    <Table label="Wait by repository, the longest first" className="queue-waits" sticky>
      <thead>
        <tr>
          <Heads name="Repository" />
        </tr>
      </thead>
      <tbody style={roomFor(waiting)}>
        {rows.map((r) => (
          <tr key={r.repo}>
            <Td className="queue-name">
              <ClipLink
                className="dt-name row-link"
                to={href({ name: 'queue', only: r.repo })}
                tip={`Show only ${nameOf(r.repo)}`}
              >
                <RepoName repo={r.repo} />
              </ClipLink>
            </Td>
            <Td className="col-num mono queue-opt">{exact('count', r.jobs)}</Td>
            <Td className="col-num mono queue-opt">{duration(r.wait_p50_s)}</Td>
            <Td className="queue-p95">
              <Wait p95={r.wait_p95_s} top={top} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

/** `onBy` offers the other grouping, and `hrefOf` is where a label leads. */
export type WaitsPanelProps = LabelRowsProps & {
  report: QueueReport | undefined
  by: WaitsBy
  onBy?: ((by: WaitsBy) => void) | undefined
  loading: boolean
  stale: boolean
}

/** How long jobs wait, by runner label or by repository. */
export const WaitsPanel = (p: WaitsPanelProps) => {
  const { report, waits, target, picked, hrefOf, by, onBy, loading, stale } = p
  const repos = report?.repos ?? []
  const byRepo = by === 'repository'
  const counted = waits.reduce((sum, w) => sum + w.group.jobs, 0)
  const print = report
    ? [readLine(report.coverage), skippedLine(report.skipped, counted)].filter(Boolean).join(' ')
    : ''
  return (
    <Cell
      id="queue-waits"
      size="fill"
      title="Wait for a runner"
      info="The time from the moment a job could start to the moment a machine took it. The runner whose slowest jobs waited longest stands first. Of a range with more than 150 runs, the newest 100 are read and 50 of the others, spread over the rest of the range."
      meta={
        loading || (byRepo ? repos : waits).length === 0
          ? undefined
          : byRepo
            ? plural(repos.length, 'repository', 'repositories')
            : plural(waits.length, 'runner')
      }
      data={byRepo ? repos : waits.map((w) => w.group)}
      stale={stale}
      actions={
        onBy ? (
          <Segmented label="Group the waits by" value={by} options={groupings} onChange={onBy} />
        ) : undefined
      }
    >
      {loading || !report ? (
        <Skeleton lines={6} />
      ) : (byRepo ? repos : waits).length === 0 ? (
        <NothingFound
          title="No started job in this range"
          why="How long jobs waited shows here once jobs ran inside the selected time range."
          seen={{ ...seenJobs(readSampled(report.coverage)), missing: print }}
        />
      ) : (
        <div className="queue-slot">
          {byRepo ? (
            <RepoRows repos={repos} />
          ) : (
            <LabelRows waits={waits} target={target} picked={picked} hrefOf={hrefOf} />
          )}
          {print ? <p className="queue-print">{print}</p> : null}
        </div>
      )}
    </Cell>
  )
}
