import type { ReactNode } from 'react'
import { href, type FlakyList } from '../../app/route'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Badge, RelativeTime, Table, Td, Th } from '../../ui'
import '../e2e/e2e.css'
import { Marked, RowGo, RowName } from '../e2e/parts'
import { NameHead, Ranked, RepoCell, RepoHead, type HeadNote } from '../e2e/StatRows'
import { flipPct, flipTone, testKey } from './derive'
import { endText, quarantineText } from './quarantine'
import type { FlakyTest, Quarantine } from './types'

/** What the two lists are called. */
export const flakyLabels: Record<FlakyList, string> = { flaky: 'Flaky', quarantined: 'Quarantined' }

/** What each list holds, and in which order. */
export const aboutFlaky: Record<FlakyList, string> = {
  flaky: 'The tests that failed and passed on the same commit, the most often first.',
  quarantined: 'The tests somebody set aside: their failures are shown and count for nothing.',
}

type Column = {
  head: string
  tip: string
  size?: string
  opt?: string
  ranks?: true
  cell: (t: FlakyTest, now: number) => ReactNode
}

const Ended = ({ of: q, children }: { of: Quarantine; children: string }) => (
  <Badge tone="warn" title={quarantineText(q)}>
    {children}
  </Badge>
)

const rate: Column = {
  head: 'How often',
  tip: 'The share of its commits that both failed and passed the test.',
  cell: (t) => (t.shas > 0 ? <Badge tone={flipTone(t.flip_rate)}>{flipPct(t.flip_rate)}</Badge> : '–'),
}
const commits: Column = {
  head: 'Commits',
  tip: 'The commits that both failed and passed the test, of the commits it ran on.',
  opt: 'e2e-opt-attempts',
  cell: (t) => (t.shas > 0 ? `${t.flips} of ${t.shas}` : '–'),
}
const last: Column = {
  head: 'Last time',
  tip: 'When a commit last both failed and passed the test.',
  opt: 'e2e-opt-attempts',
  cell: (t, now) => (t.last_flip ? <RelativeTime at={t.last_flip} now={now} /> : '–'),
}
const until: Column = {
  head: 'Until',
  tip: 'The first day on which a failure counts again.',
  size: 'e2e-w-date',
  cell: ({ quarantine: q }) => (q?.expired ? <Ended of={q}>Ended</Ended> : q ? endText(q) : '–'),
}
const actor: Column = {
  head: 'Set aside by',
  tip: 'Who set the test aside.',
  size: 'e2e-w-rate',
  opt: 'e2e-opt-project',
  cell: (t) => t.quarantine?.actor || '–',
}

const columns: Record<FlakyList, Column[]> = {
  flaky: [commits, last, { ...rate, ranks: true }],
  quarantined: [actor, { ...rate, opt: 'e2e-opt-attempts' }, until],
}

type FlakyRowsProps = {
  tests: readonly FlakyTest[]
  list: FlakyList
  label: string
  fleet: boolean
  to: (test: FlakyTest) => string
  open: string | undefined
  note: HeadNote
}

/** Flaky tests, the most often first, or the ones that are set aside with the end of it; a row opens the history of the test, and `open` is the one on screen. */
export const FlakyRows = ({ tests, list, label, fleet, to, open, note }: FlakyRowsProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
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
        {tests.map((t) => (
          <tr
            key={testKey(t)}
            className={testKey(t) === open ? 'is-open' : undefined}
            data-context={href({ name: 'repo', repo: t.repo, tab: 'overview' })}
          >
            <Td label="Test">
              <Marked
                marks={
                  list === 'flaky' && t.quarantine?.expired ? (
                    <Ended of={t.quarantine}>Quarantine ended</Ended>
                  ) : null
                }
              >
                <RowName
                  to={to(t)}
                  {...(t.suite ? { lead: t.suite } : {})}
                  {...(t.project ? { trail: t.project } : {})}
                  repo={fleet ? t.repo : undefined}
                  sub={[t.suite, t.project].filter(Boolean).join(' · ')}
                  tip={
                    <span className="ln-tip">
                      <span>{t.name}</span>
                      <span className="ln-tip-meta">
                        {[t.suite, t.project, t.file, plural(t.runs, 'run')].filter(Boolean).join(' · ')}
                      </span>
                    </span>
                  }
                >
                  {t.name}
                </RowName>
              </Marked>
              <RowGo />
            </Td>
            {fleet ? <RepoCell repo={t.repo} to={href({ name: 'flaky', only: t.repo })} /> : null}
            {columns[list].map((c) => (
              <Td key={c.head} label={c.head} className={`col-num mono ${c.opt ?? ''}`.trim()}>
                {c.cell(t, now)}
              </Td>
            ))}
          </tr>
        ))}
      </tbody>
    </Table>
  )
}
