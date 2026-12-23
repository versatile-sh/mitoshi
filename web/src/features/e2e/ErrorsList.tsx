import { go } from '../../app/navigate'
import { count, dateTime, plural, relative } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Cell,
  CopyButton,
  Empty,
  ErrorState,
  Icon,
  Menu,
  Note,
  Popover,
  Skeleton,
  Stat,
  StatGrid,
} from '../../ui'
import { useBeside } from './Beside'
import { causeParts, restOf } from './causeText'
import { ms } from './derive'
import { useE2EScope } from './e2eApi'
import { ErrorRows, errorRunHref, ErrorTestRows, errorTitle, HIDDEN_TEXT } from './ErrorRows'
import { useE2eErrorsInfiniteQuery, useE2eErrorTestsInfiniteQuery } from './errorsApi'
import type { ErrorStat } from './errorStats'
import { SaveItem } from './ListBar'
import { listedKey, openHref, useOpened, type Listed, type ResultsRoute } from './openIn'
import { OpenHead } from './OpenHead'
import { LongName } from './parts'
import { runName } from './PastStrip'
import { NoRow, rankedIn } from './ResultLists'
import { stackName } from './stacks'
import { isSwapping, NextRows, StatList } from './StatList'

const about =
  'Failed attempts with the same error over the runs of the time range, the most frequent first. Long numbers, times and generated names are left out of the comparison, because they change from run to run.'

const Figures = ({ error: e }: { error: ErrorStat }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <div className="e2e-tiles">
      <StatGrid compact>
        <Stat
          id="e2e-error-count"
          title="Failed attempts"
          info="Attempts that failed with this error over the time range, retries included."
          value={count(e.count)}
          sub={`in ${plural(e.runs, 'run')}`}
        />
        <Stat
          id="e2e-error-lost"
          title="Time lost"
          info="The time of the attempts that failed with this error, added up."
          {...(e.duration_ms === null
            ? { off: 'Not available. No report of them has times.' }
            : { value: ms(e.duration_ms), sub: 'in these attempts' })}
        />
        <Stat
          id="e2e-error-first"
          title="First seen"
          info="The oldest run of the time range that had it."
          value={relative(e.first_at, now)}
          sub={dateTime(Date.parse(e.first_at))}
        />
        <Stat
          id="e2e-error-last"
          title="Last seen"
          info="The newest run that had it."
          value={relative(e.last_at, now)}
          sub={`${runName(e.last_run)}${e.last_run.branch ? ` on ${e.last_run.branch}` : ''}`}
          drill={{
            to: errorRunHref({ repo: e.repo, run: e.last_run, tool: e.frameworks[0] }),
            label: 'Open the newest run that had it',
          }}
        />
      </StatGrid>
    </div>
  )
}

type PaneProps = Listed & {
  route: ResultsRoute
  known: ErrorStat | undefined
  onClose?: (() => void) | undefined
}

/** One error beside the list it was opened in: how often and since when, its whole text, and the tests that had it. */
const ErrorPane = ({ route, repo, id, known, onClose }: PaneProps) => {
  const arg = { ...useE2EScope(repo, route), error: id }
  const query = useE2eErrorTestsInfiniteQuery(arg)
  const data = query.currentData?.pages[0]
  const tests = query.currentData?.pages.flatMap((p) => p.tests) ?? []
  const e = data?.error ?? known
  const more = restOf(e?.message ?? '')
  return (
    <div className="e2e-one" key={`${repo}/${id}`}>
      {e ? (
        <OpenHead
          name={
            <h2 className="e2e-title is-error mono">
              <LongName>{causeParts(errorTitle(e)).name}</LongName>
            </h2>
          }
          place={[route.only ? '' : nameOf(repo), ...e.frameworks.map(stackName), plural(e.tests, 'test')]
            .filter(Boolean)
            .join(' · ')}
          tools={e.message ? <CopyButton text={e.message} subject="error" label={null} /> : null}
          menu={
            <Popover
              label="More about this error"
              placement="end"
              caret={false}
              triggerClassName="is-quiet"
              trigger={<Icon name="more" size={16} />}
            >
              {(close) => (
                <Menu label="More about this error">
                  <SaveItem path="e2e/errors/tests" params={arg} onDone={close}>
                    Save the tests with this error as CSV
                  </SaveItem>
                </Menu>
              )}
            </Popover>
          }
          closeLabel="Close the error"
          onClose={onClose}
        />
      ) : null}
      <div className="e2e-one-body">
        {e ? <Figures error={e} /> : null}
        <div className="e2e-panels">
          <div className="e2e-side">
            {e && (more || !e.message) ? (
              <Cell id="e2e-error-text" title="Message" size="flow" reason="The text of one error.">
                {more ? <p className="e2e-message mono">{more}</p> : <Note icon="key">{HIDDEN_TEXT}</Note>}
              </Cell>
            ) : null}
            <Cell
              id="e2e-error-tests"
              title="Tests with this error"
              size="grow"
              body="list"
              meta={data ? plural(data.total, 'test') : undefined}
              info="Each test that had the error in the time range, the one with most runs first. Open one to see it in the newest run where it had the error."
            >
              {query.isError && !data ? (
                <ErrorState error={query.error} onRetry={() => void query.refetch()} />
              ) : !data ? (
                <Skeleton lines={4} />
              ) : tests.length === 0 ? (
                <Empty title="No run of this time range had this error">
                  It was seen in another time range, or its runs are older than the store keeps.
                </Empty>
              ) : (
                <>
                  <ErrorTestRows repo={repo} tests={tests} />
                  <NextRows query={query} rows={tests.length} />
                </>
              )}
            </Cell>
          </div>
        </div>
      </div>
    </div>
  )
}

/** The errors of the followed repositories or of one of them over the time range, with the open one beside them. */
export const ErrorsList = ({ route }: { route: ResultsRoute }) => {
  const repo = route.only ?? ''
  const scope = useE2EScope(repo, route)
  const query = useE2eErrorsInfiniteQuery(scope)
  const data = query.data?.pages[0]
  const errors = query.data?.pages.flatMap((p) => p.errors) ?? []
  const beside = useBeside()
  const { row, asked } = useOpened(route, errors)
  const close = () => go(openHref(route, null))
  const open = row && (beside || asked) ? listedKey(row) : ''
  const known = errors.find((e) => listedKey(e) === open)
  return (
    <StatList
      label="Most common errors"
      view="errors"
      repo={repo}
      csv={{ path: 'e2e/errors', params: scope, name: 'the errors' }}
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
      pane={{
        row: open,
        label: known ? `Error: ${causeParts(errorTitle(known)).name}` : 'The open error',
        asked,
        beside,
        onClose: close,
        body:
          row && open ? (
            <ErrorPane
              {...{ route, known }}
              repo={row.repo}
              id={row.id}
              onClose={beside ? undefined : close}
            />
          ) : null,
      }}
    >
      <ErrorRows
        errors={errors}
        fleet={!repo}
        to={(e) => openHref(route, e)}
        open={open}
        note={{
          ...(data && rankedIn(route, count(data.total), data.coverage, ['framework'])),
          about,
        }}
      />
    </StatList>
  )
}
