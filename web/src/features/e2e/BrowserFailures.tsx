import type { RunKey } from '../../api/api'
import { runHref } from '../../app/route'
import { plural } from '../../lib/format'
import { RouteLink } from '../../ui'
import { notableText } from './derive'
import { useE2EReport } from './e2eApi'
import { stackName } from './stacks'

/** The browser tests that failed in a run whose jobs may all have passed, each tool with a link to its causes; nothing when none failed. */
export const BrowserFailures = ({ run }: { run: RunKey }) => {
  const tools = (useE2EReport(run).currentData?.runs ?? [])
    .filter((r) => r.totals.failed > 0)
    .toSorted((a, b) => b.totals.failed - a.totals.failed)
  if (tools.length === 0) return null
  const failed = tools.reduce((sum, t) => sum + t.totals.failed, 0)
  return (
    <section className="run-browser" aria-label="Browser tests that failed">
      <h3>{plural(failed, 'browser test')} failed</h3>
      <ul>
        {tools.map((t) => (
          <li key={t.framework}>
            <RouteLink className="row-link" to={runHref(run, { tab: 'tests', tests: { tool: t.framework } })}>
              {stackName(t.framework)}
            </RouteLink>
            <span>
              {notableText(t.totals)} of {plural(t.totals.tests, 'test')}
            </span>
          </li>
        ))}
      </ul>
    </section>
  )
}
