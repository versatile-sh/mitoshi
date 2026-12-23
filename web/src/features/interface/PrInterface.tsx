import { runHref, type TestsFocus } from '../../app/route'
import { plural } from '../../lib/format'
import { Icon, RouteLink, type IconName } from '../../ui'
import {
  baseName,
  countText,
  moveOf,
  noBaseText,
  pullLine,
  shareOf,
  shareText,
  type PullLine,
} from './derive'
import { ACCESSIBILITY, INTERFACE } from './sources'
import type { PullRunInterface } from './types'

const icons: Partial<Record<PullLine['tone'], IconName>> = { ok: 'check', warn: 'alert' }

const nowText = (r: PullRunInterface): string => {
  const move = r.gaps.length === 0 && r.base?.partial === false ? moveOf(r.total, r.base.total) : null
  return [
    r.total ? `${shareText(shareOf(r.total))} of ${plural(r.total.controls, 'control')} in use` : '',
    r.total && move ? `${move.way} ${move.text}` : '',
    r.problems === null ? '' : plural(r.problems, 'accessibility problem'),
  ]
    .filter(Boolean)
    .join(', ')
}

const factsOf = (r: PullRunInterface, { compared }: PullLine): string =>
  [
    r.workflow,
    compared ? nowText(r) : r.total ? `${countText(r.total)} in use` : '',
    r.base ? `against ${baseName(r.base)}` : noBaseText(r.no_base),
    r.gaps.length > 0 ? 'the run may lack a part' : '',
  ]
    .filter(Boolean)
    .join(' · ')

const Run = ({ repo, run: r, line }: { repo: string; run: PullRunInterface; line: PullLine }) => {
  const to = (tests: TestsFocus) =>
    runHref({ repo, id: r.run_id, attempt: r.run_attempt }, { tab: 'tests', tests })
  return (
    <section className="pr-wf" aria-label={`${r.workflow || 'Workflow'}, interface`}>
      <header className="pr-wf-head">
        <span className={`status-icon tone-${line.tone}`} aria-hidden>
          <Icon name={icons[line.tone] ?? 'info'} />
        </span>
        <h3 className="pr-wf-name">{line.text}</h3>
        {r.total ? (
          <RouteLink className="goes" to={to({ tool: INTERFACE })}>
            Interface
          </RouteLink>
        ) : null}
        {r.problems === null ? null : (
          <RouteLink className="goes" to={to({ tool: ACCESSIBILITY })}>
            Accessibility
          </RouteLink>
        )}
      </header>
      <p className="pr-test-line muted">{factsOf(r, line)}</p>
    </section>
  )
}

/** What the runs of a pull request did to the interface, one sentence for each run that left files about it, after the comparison of its browser tests. */
export const PrInterface = ({ repo, runs }: { repo: string; runs: readonly PullRunInterface[] }) =>
  runs.map((run) => {
    const line = pullLine(run)
    return line ? <Run key={run.run_id} repo={repo} run={run} line={line} /> : null
  })
