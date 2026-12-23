import type { ReactNode } from 'react'
import type { SpeedList } from '../../app/route'
import { count, plural } from '../../lib/format'
import { Badge, RepoName, ShareBar, Table, Td, Th } from '../../ui'
import { ms } from '../e2e/derive'
import '../e2e/e2e.css'
import { RowGo, RowName } from '../e2e/parts'
import { NameHead, Ranked, RepoHead, type HeadNote } from '../e2e/StatRows'
import { changeText, shortPkg, slowerBy, speedKey } from './derive'
import type { PackageShare, ProfileRow } from './types'

/** A list of the page that has a test in each row. */
export type TestsBySpeed = Exclude<SpeedList, 'packages'>

type Column = {
  head: string
  tip: string
  size?: string
  opt?: string
  ranks?: true
  cell: (r: ProfileRow) => ReactNode
}

const secs = (s: number): string => ms(s * 1000)

const usual: Column = {
  head: 'Usual',
  tip: 'Half of its runs took this long or less.',
  opt: 'e2e-opt-attempts',
  cell: (r) => secs(r.p50_s),
}
const slowest: Column = {
  head: 'Slowest 5%',
  tip: 'The slowest 5% of its runs took this long or longer.',
  cell: (r) => secs(r.p95_s),
}
const seen: Column = {
  head: 'Runs',
  tip: 'The runs with a time of the test.',
  size: 'e2e-w-slim',
  opt: 'e2e-opt-project',
  cell: (r) => r.runs,
}
const spread: Column = {
  head: 'Spread',
  tip: 'How far its times usually lie from their average, as a share of it.',
  ranks: true,
  cell: (r) => `${Math.round(r.cv * 100)}%`,
}
const newest: Column = {
  head: 'Newest',
  tip: 'Its time in the newest run.',
  opt: 'e2e-opt-attempts',
  cell: (r) => secs(r.latest_s),
}
const change: Column = {
  head: 'Change',
  tip: 'Its newest time against the usual time of the runs before.',
  opt: 'e2e-opt-attempts',
  size: 'e2e-w-tight',
  cell: (r) => <Badge tone="warn">{changeText(r.regression_pct)}</Badge>,
}
const slower: Column = {
  head: 'Slower by',
  tip: 'How much longer the newest run took than the runs before usually did.',
  ranks: true,
  cell: (r) => secs(slowerBy(r)),
}
const failed: Column = {
  head: 'Failed',
  tip: 'The runs where it failed.',
  size: 'e2e-w-tight',
  ranks: true,
  cell: (r) => r.failed,
}
const failure: Column = {
  head: 'Of its runs',
  tip: 'The runs where it failed, as a share of the runs with a result of it.',
  size: 'e2e-w-rate',
  opt: 'e2e-opt-attempts',
  cell: (r) => <ShareBar value={r.runs > 0 ? (100 * r.failed) / r.runs : 0} tone="danger" />,
}

const columns: Record<TestsBySpeed, Column[]> = {
  slowest: [seen, usual, { ...slowest, ranks: true }],
  variable: [{ ...slowest, opt: 'e2e-opt-project' }, usual, spread],
  regressions: [newest, change, slower],
  failing: [failure, failed],
}

type SpeedRowsProps = {
  rows: readonly ProfileRow[]
  list: TestsBySpeed
  label: string
  fleet: boolean
  to: (row: ProfileRow) => string
  open: string | undefined
  note: HeadNote
}

const RepoTd = ({ repo }: { repo: string }) => (
  <Td label="Repository" className="e2e-opt-signs">
    <span className="ln-quiet clip">
      <RepoName repo={repo} />
    </span>
  </Td>
)

/** Tests with the figures of the question asked, the column that orders them marked; a row opens the test, and `open` is the one on screen. */
export const SpeedRows = ({ rows, list, label, fleet, to, open, note }: SpeedRowsProps) => (
  <Table className="ln-table e2e-table is-opening" label={label} sticky>
    <thead>
      <tr>
        <NameHead note={note}>Test</NameHead>
        {fleet ? <RepoHead /> : null}
        {columns[list].map((c) => (
          <Th
            key={c.head}
            num
            tip={c.tip}
            className={[c.size ?? 'e2e-w-num', c.opt ?? ''].filter(Boolean).join(' ')}
          >
            {c.ranks ? <Ranked>{c.head}</Ranked> : c.head}
          </Th>
        ))}
      </tr>
    </thead>
    <tbody>
      {rows.map((r) => (
        <tr key={speedKey(r)} className={speedKey(r) === open ? 'is-open' : undefined}>
          <Td label="Test">
            <span className="dt-cell">
              <RowName
                to={to(r)}
                lead={shortPkg(r.pkg)}
                repo={fleet ? r.repo : undefined}
                sub={shortPkg(r.pkg)}
                tip={
                  <span className="ln-tip">
                    <span>{r.name}</span>
                    <span className="ln-tip-meta">{[r.repo, r.pkg, plural(r.runs, 'run')].join(' · ')}</span>
                  </span>
                }
              >
                {r.name}
              </RowName>
            </span>
            <RowGo />
          </Td>
          {fleet ? <RepoTd repo={r.repo} /> : null}
          {columns[list].map((c) => (
            <Td key={c.head} label={c.head} className={`col-num mono ${c.opt ?? ''}`.trim()}>
              {c.cell(r)}
            </Td>
          ))}
        </tr>
      ))}
    </tbody>
  </Table>
)

type PackageRowsProps = { packages: readonly PackageShare[]; label: string; fleet: boolean; note: HeadNote }

/** The packages by the part of the measured test time that each one took. */
export const PackageRows = ({ packages, label, fleet, note }: PackageRowsProps) => (
  <Table className="ln-table e2e-table" label={label} sticky>
    <thead>
      <tr>
        <NameHead note={note}>Package</NameHead>
        {fleet ? <RepoHead /> : null}
        <Th num className="e2e-w-slim e2e-opt-attempts" tip="Its tests with a time in these runs.">
          Tests
        </Th>
        <Th num className="e2e-w-num" tip="The time of its tests in all of these runs together.">
          Time
        </Th>
        <Th num className="e2e-w-rate" tip="Its part of the time of all tests in these runs.">
          <Ranked>Share</Ranked>
        </Th>
      </tr>
    </thead>
    <tbody>
      {packages.map((p) => (
        <tr key={`${p.repo} ${p.pkg}`}>
          <Td label="Package">
            <span className="dt-cell">
              <RowName
                to={null}
                repo={fleet ? p.repo : undefined}
                sub={plural(p.tests, 'test')}
                tip={`${p.repo} ${p.pkg}`}
              >
                {p.pkg}
              </RowName>
            </span>
          </Td>
          {fleet ? <RepoTd repo={p.repo} /> : null}
          <Td label="Tests" className="col-num mono e2e-opt-attempts">
            {count(p.tests)}
          </Td>
          <Td label="Time" className="col-num mono">
            {secs(p.total_s)}
          </Td>
          <Td label="Share" className="col-num mono">
            <ShareBar value={p.share * 100} />
          </Td>
        </tr>
      ))}
    </tbody>
  </Table>
)
