import { href, runHref } from '../../app/route'
import { poll } from '../../api/api'
import { useNow } from '../../lib/now'
import { Badge, Cell, ErrorState, RelativeTime, RouteLink, Skeleton, Table, useFirstLoad } from '../../ui'
import { GuidedEmpty, routeAction } from '../onboarding/empty'
import { useAlertEffectQuery, useRecentAlertsQuery } from './api'
import { eventLabel } from './derive'
import { effectText, sumOf } from './effect'
import type { AlertingView, Delivery } from './types'

const outcome: Record<Delivery['outcome'], { tone: 'ok' | 'danger' | 'warn'; text: string }> = {
  sent: { tone: 'ok', text: 'Sent' },
  failed: { tone: 'danger', text: 'Failed' },
  dropped: { tone: 'warn', text: 'Dropped' },
}

const nameOf = (view: AlertingView, id: string): string =>
  view.detectors.find((d) => d.id === id)?.title ??
  view.rules.find((r) => r.id === id)?.title ??
  view.external.find((e) => e.id === id)?.program ??
  id

const Fired = ({ view }: { view: AlertingView }) => {
  const now = useNow(60_000)
  const { data, isLoading, isError, error, refetch } = useAlertEffectQuery(undefined, poll(15_000))
  const rows = Object.entries(data?.detectors ?? {})
    .map(([id, counts]) => ({
      id,
      counts,
      flagged: sumOf(counts).flagged,
      last: counts.findIndex((n) => (n ?? 0) > 0),
    }))
    .filter((r) => r.flagged > 0)
    .toSorted((a, b) => a.last - b.last || b.flagged - a.flagged)
  return (
    <Cell
      id="alerting-fired"
      size="grow"
      title="Rules that fired"
      info="What the detectors and rules say about the last finished runs. One that is off is listed too, with what it would have flagged."
      scroll
      data={rows}
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : isLoading || !data ? (
        <Skeleton lines={6} />
      ) : rows.length === 0 ? (
        <GuidedEmpty
          title="Nothing fired in the last runs"
          why={
            data.runs.length === 0
              ? 'No finished run is known yet.'
              : `${data.runs.length} runs were looked at.`
          }
          action={routeAction({ name: 'settings', tab: 'detectors' }, 'Tune the detectors')}
        />
      ) : (
        <Table>
          <thead>
            <tr>
              <th scope="col">Rule</th>
              <th scope="col">Effect</th>
              <th scope="col">Last run it flagged</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => {
              const run = data.runs[r.last]
              return (
                <tr key={r.id}>
                  <td>
                    {nameOf(view, r.id)} <span className="mono muted">{r.id}</span>
                  </td>
                  <td>{effectText(r.counts)}</td>
                  <td>
                    {run ? (
                      <>
                        <RouteLink
                          className="row-link"
                          to={runHref({ repo: run.repo, id: run.id, attempt: run.attempt })}
                        >
                          {run.workflow} {run.number ? `#${run.number}` : run.id}
                        </RouteLink>{' '}
                        <span className="muted">
                          <RelativeTime at={run.created_at} now={now} />
                        </span>
                      </>
                    ) : null}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </Table>
      )}
    </Cell>
  )
}

const Sent = () => {
  const now = useNow(60_000)
  const { data, isLoading, isError, error, refetch } = useRecentAlertsQuery(undefined, poll(10_000))
  const first = useFirstLoad(isLoading, data !== undefined)
  return (
    <Cell
      id="alerting-sent"
      size="grow"
      title="Messages sent"
      info="The last 200 messages since this server started, with what the other side answered."
      scroll
      data={data?.deliveries}
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : first || !data ? (
        <Skeleton lines={6} />
      ) : data.deliveries.length === 0 ? (
        <GuidedEmpty
          title="No message was sent since the server started"
          why="A sink sends when a run matches one of its events, or when you send a test message."
          action={routeAction({ name: 'alerting', tab: 'sinks' }, 'Open the sinks')}
        />
      ) : (
        <Table>
          <thead>
            <tr>
              <th scope="col">When</th>
              <th scope="col">Sink</th>
              <th scope="col">About</th>
              <th scope="col">Result</th>
            </tr>
          </thead>
          <tbody>
            {data.deliveries.map((d, i) => (
              <tr key={`${d.at}-${d.sink}-${i}`}>
                <td className="al-nowrap">
                  <RelativeTime at={d.at} now={now} />
                </td>
                <td className="mono">{d.sink}</td>
                <td>
                  {d.event === 'test' ? (
                    'Test message'
                  ) : (
                    <>
                      <RouteLink
                        className="row-link"
                        to={runHref({ repo: d.repo, id: d.run_id, attempt: d.attempt })}
                      >
                        {d.workflow || d.run_id}
                      </RouteLink>{' '}
                      <span className="muted">
                        in <RouteLink to={href({ name: 'runs', repo: d.repo })}>{d.repo}</RouteLink>,{' '}
                        {eventLabel(d.event)}
                      </span>
                    </>
                  )}
                </td>
                <td>
                  <Badge tone={outcome[d.outcome].tone}>{outcome[d.outcome].text}</Badge>{' '}
                  <span className="muted">{d.error ?? (d.status ? `${d.status} in ${d.ms} ms` : '')}</span>
                </td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </Cell>
  )
}

/** What the rules said about the last runs, and the messages that left this server. */
export const LatelyTab = ({ view }: { view: AlertingView }) => (
  <>
    <Fired view={view} />
    <Sent />
  </>
)
