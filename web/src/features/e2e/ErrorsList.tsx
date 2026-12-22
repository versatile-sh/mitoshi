import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { CopyButton, Empty, LinkButton, Note, RelativeTime, RouteLink } from '../../ui'
import { ms } from './derive'
import { useE2EScope } from './e2eApi'
import { useE2eErrorsInfiniteQuery, useE2eErrorTestsInfiniteQuery } from './errorsApi'
import { ErrorRows, errorRunHref, ErrorTestRows, HIDDEN_TEXT } from './ErrorRows'
import type { ErrorStat } from './errorStats'
import type { ResultsRoute } from './ResultFilters'
import { NoRow, rankedIn } from './ResultLists'
import { isSwapping, StatList } from './StatList'
import { runName } from './TestHistory'

const common = {
  title: 'Most common errors',
  info: 'Failed attempts with the same error over the runs of the time range, the most frequent first. Long numbers, times and generated names are left out of the comparison, because they change from run to run.',
}

/** The errors of the followed repositories or of one of them over the time range. */
export const ErrorsList = ({ route }: { route: ResultsRoute }) => {
  const repo = route.repo ?? ''
  const scope = useE2EScope(repo, route)
  const query = useE2eErrorsInfiniteQuery(scope)
  const data = query.data?.pages[0]
  const errors = query.data?.pages.flatMap((p) => p.errors) ?? []
  return (
    <StatList
      {...common}
      csv={{ path: 'e2e/errors', params: scope, name: 'the errors' }}
      meta={data ? rankedIn(route, plural(data.total, 'error'), data.coverage, ['framework']) : undefined}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={errors.length}
      empty={
        data?.coverage.runs ? (
          <Empty title="No test failed in this time range">
            {`${plural(data.coverage.runs, 'run')} read, retries included.`}
          </Empty>
        ) : (
          <NoRow route={route} kept={data?.coverage.stored_history ?? true} />
        )
      }
    >
      <ErrorRows errors={errors} fleet={!repo} />
    </StatList>
  )
}

const Said = ({ error: e }: { error: ErrorStat }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <div className="e2e-said">
      {e.message ? (
        <div className="e2e-said-text">
          <p className="e2e-message mono">{e.message}</p>
          <CopyButton text={e.message} subject="error" label={null} />
        </div>
      ) : (
        <Note icon="key">{HIDDEN_TEXT}</Note>
      )}
      <p className="e2e-sub muted">
        {plural(e.count, 'failed attempt')} in {plural(e.runs, 'run')}
        {e.duration_ms === null ? '' : `, ${ms(e.duration_ms)} lost`}. First seen{' '}
        <RelativeTime at={e.first_at} now={now} />, last seen <RelativeTime at={e.last_at} now={now} /> in{' '}
        <RouteLink to={errorRunHref({ repo: e.repo, run: e.last_run, tool: e.frameworks[0] })}>
          {runName(e.last_run)}
        </RouteLink>
        .
      </p>
    </div>
  )
}

/** One error of a repository: what it says, how often and since when, and the tests that had it. */
export const ErrorTests = ({ route, repo, error }: { route: ResultsRoute; repo: string; error: string }) => {
  const arg = { ...useE2EScope(repo, route), error }
  const query = useE2eErrorTestsInfiniteQuery(arg)
  const data = query.data?.pages[0]
  const tests = query.data?.pages.flatMap((p) => p.tests) ?? []
  const { error: _, ...list } = route
  return (
    <StatList
      title="Tests with this error"
      csv={{ path: 'e2e/errors/tests', params: arg, name: 'the tests with this error' }}
      info="Each test that had the error in the time range, the one with most runs first. Open one to see it in the newest run where it had the error."
      meta={data ? plural(data.total, 'test') : undefined}
      query={query}
      loaded={data !== undefined}
      busy={isSwapping(query)}
      rows={tests.length}
      empty={
        <Empty title="No run of this time range had this error">
          It was seen in another time range, or its runs are older than the store keeps.
        </Empty>
      }
      actions={
        <LinkButton href={href(list)} icon="arrow-left">
          All errors
        </LinkButton>
      }
    >
      {data?.error ? <Said error={data.error} /> : null}
      <ErrorTestRows repo={repo} tests={tests} />
    </StatList>
  )
}
