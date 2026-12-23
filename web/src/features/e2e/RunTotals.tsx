import type { TestsFocus } from '../../app/route'
import { count as countText, plural } from '../../lib/format'
import { Note, Stat, StatGrid, Tip } from '../../ui'
import { carriedText, isAside, isAsideNote, missingText, notesFor, notesText } from './derive'
import { fullReport, listText, reportName, sentences, stackName, stackOf } from './stacks'
import type { E2EReport, E2ERun, Outcome } from './types'

/** The results on screen, and the tools they come from. */
export type Shown = { run: E2ERun; tools: readonly E2ERun[] }

const passedShare = (n: number, of: number): number =>
  of > n ? Math.min(99, Math.round((100 * n) / of)) : of > 0 ? 100 : 0

const flakyFigure = ({ run: { totals }, tools }: Shown) => {
  const blind = tools.filter((r) => r.totals.flaky === null)
  if (totals.flaky === null) {
    const [only] = tools
    const how = tools.length === 1 && only ? fullReport(only.framework) : ''
    return {
      off: how
        ? 'Not available in this report.'
        : 'Not available. No report of this run tells if a test needed a retry.',
    }
  }
  const said = totals.flaky > 0 ? 'passed on a retry' : 'no test needed a retry to pass'
  return {
    value: countText(totals.flaky),
    tone: totals.flaky > 0 ? ('warn' as const) : ('neutral' as const),
    sub:
      blind.length > 0 ? `${said}; ${listText(blind.map((r) => stackName(r.framework)))} cannot tell` : said,
  }
}

const failedText = (run: E2ERun): { aside: number; text: string } => {
  const failed = run.tests.filter((x) => x.outcome === 'failed')
  const open = failed.filter((x) => !isAside(x))
  const fresh = open.filter((x) => x.failure === 'new').length
  const known = open.filter((x) => x.failure === 'known').length
  const broken = open.filter((x) => x.broken).length
  const aside = failed.length - open.length
  const ages = [
    fresh ? `${countText(fresh)} new` : '',
    known ? `${countText(known)} known` : '',
    aside ? `${countText(aside)} quarantined` : '',
  ]
  const said = [ages.filter(Boolean).join(', '), broken ? `${countText(broken)} broken` : ''].filter(Boolean)
  return { aside, text: run.totals.failed === 0 ? '' : said.join('; ') }
}

const neverText = (tools: readonly E2ERun[]): string[] =>
  tools
    .map((r) => {
      const n = r.specs.filter((s) => s.not_run_reason).length
      const { unit, units } = stackOf(r.framework)
      return n > 0 ? `${plural(n, unit, units)} never started` : ''
    })
    .filter(Boolean)

type TotalsProps = Shown & { focus: TestsFocus; link: (next: TestsFocus) => string }

const figures = {
  failed: ['failed'],
  flaky: ['flaky'],
  passed: ['passed'],
  idle: ['skipped', 'not_run'],
} as const satisfies Record<string, readonly Outcome[]>

type FigureName = keyof typeof figures

const names: readonly FigureName[] = ['failed', 'flaky', 'passed', 'idle']

const same = (a: readonly string[], b: readonly string[]): boolean =>
  a.length === b.length && a.every((x) => b.includes(x))

/** The results of a run in four figures; each one lists its tests, and lists them all again when it is pressed once more. */
export const Totals = ({ run, tools, focus, link }: TotalsProps) => {
  const t = run.totals
  const { aside, text } = failedText(run)
  const picked = names.find((n) => same(figures[n], focus.outcome ?? []))
  const { outcome: _outcome, test: _test, retry: _retry, ...rest } = focus
  const drill = (n: FigureName, count: number) =>
    count > 0
      ? {
          drill: {
            to: link(n === picked ? rest : { ...rest, view: 'tests', outcome: [...figures[n]] }),
            label: n === picked ? 'Show every test again' : 'List these tests',
          },
        }
      : {}
  return (
    <div className="e2e-tiles" data-picked={picked}>
      <StatGrid compact>
        <Stat
          id="e2e-failed"
          title="Failed"
          info="Tests that failed on their last attempt. New means the newest earlier result on the base branch passed. A quarantined failure is counted and does not turn the figure red."
          value={countText(t.failed)}
          tone={t.failed > aside ? 'danger' : 'neutral'}
          sub={text || `of ${plural(t.tests, 'test')}`}
          {...drill('failed', t.failed)}
        />
        <Stat
          id="e2e-flaky"
          title="Flaky"
          info="Tests that failed and then passed on a retry of this run."
          {...flakyFigure({ run, tools })}
          {...drill('flaky', t.flaky ?? 0)}
        />
        <Stat
          id="e2e-passed"
          title="Passed"
          info="Tests that passed on their first attempt, of every test the report names."
          value={countText(t.passed)}
          sub={`of ${plural(t.tests, 'test')}, ${passedShare(t.passed, t.tests)}%`}
          {...drill('passed', t.passed)}
        />
        <Stat
          id="e2e-idle"
          title="Skipped or not run"
          info="Skipped tests are left out on purpose. A test that was not run was planned, but the run ended before it."
          value={countText(t.skipped + (t.not_run ?? 0))}
          sub={[
            t.not_run === null
              ? 'skipped; not run is not available'
              : `${countText(t.skipped)} skipped, ${countText(t.not_run)} not run`,
            ...neverText(tools),
          ].join('; ')}
          {...drill('idle', t.skipped + (t.not_run ?? 0))}
        />
      </StatGrid>
    </div>
  )
}

const lacksOf = (r: E2ERun, going: boolean): string[] =>
  [
    missingText(r.shards, going),
    r.limited && stackOf(r.framework).browser
      ? sentences(`${reportName(r)} has no attempts, steps or media.`, fullReport(r.framework))
      : null,
    r.global_errors > 0
      ? `${plural(r.global_errors, 'error')} happened outside of any test, such as in a setup file: read the job log.`
      : null,
  ].filter((text) => text !== null)

const NOTED = 2

/** What the totals lack and what else a reader has to know of them, in one line: a warning when results are missing, and the rest of a long list in a tooltip. */
export const Notes = ({ run, tools, report }: Shown & { report: E2EReport }) => {
  const going = report.machines !== undefined
  const naming = (r: E2ERun, text: string): string =>
    tools.length > 1 ? `${stackName(r.framework)}: ${text}` : text
  const codes = notesFor(report.coverage, run.framework)
  const lacking = [
    ...tools.flatMap((r) => lacksOf(r, going).map((text) => naming(r, text))),
    ...notesText(codes.filter((c) => !isAsideNote(c.reason))),
  ]
  const said = [
    ...lacking,
    ...tools.flatMap((r) => {
      const carried = carriedText(r)
      return carried ? [naming(r, carried)] : []
    }),
    ...notesText(codes.filter((c) => isAsideNote(c.reason))),
  ]
  const rest = said.slice(NOTED)
  if (said.length === 0) return null
  return (
    <Note
      icon={lacking.length > 0 ? 'alert' : 'info'}
      {...(lacking.length > 0 ? { tone: 'warn' as const } : {})}
    >
      {said.slice(0, NOTED).join(' ')}{' '}
      {rest.length > 0 ? (
        <Tip tip={<span className="e2e-tip-text">{rest.join('\n')}</span>}>
          <span className="e2e-na">{plural(rest.length, 'more note')}</span>
        </Tip>
      ) : null}
    </Note>
  )
}
