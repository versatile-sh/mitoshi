import { runHref } from '../../app/route'
import { poll } from '../../api/api'
import { plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { runName } from '../../lib/runName'
import { Badge, Cell, ClipLink, ErrorState, RelativeTime, RouteLink, Skeleton, useFirstLoad } from '../../ui'
import { GuidedEmpty, routeAction } from '../onboarding/empty'
import { useAlertEffectQuery, useRecentAlertsQuery } from './api'
import { EffectStrip } from './EffectStrip'
import { effectText } from './effect'
import { firedRules, messageAnswer, messageRun, messageTitle, type FiredRule } from './lately'
import { newHref, openHref } from './openAt'
import { ToldIcon } from './Told'
import type { AlertingView, Delivery, Effect } from './types'
import { useReason } from './useReason'

const FiredRow = ({ r, effect, now }: { r: FiredRule; effect: Effect; now: number }) => (
  <li className="al-fired">
    <span className="al-fired-rule">
      <RouteLink className="goes" to={openHref('rules', r.id)}>
        {r.title}
      </RouteLink>
      <span className="mono al-code">{r.id}</span>
      {r.enabled ? null : (
        <Badge tone="neutral" title="It is switched off: this is what it would have flagged.">
          Off
        </Badge>
      )}
    </span>
    <span className="al-fired-count">
      {r.sum.flagged} of {plural(r.sum.judged, 'run')}
    </span>
    <span className="al-fired-last">
      <span>
        Last <RelativeTime at={r.last.created_at} now={now} /> in
      </span>
      <ClipLink className="goes" to={runHref(r.last)} tip={runName(r.last)}>
        {runName(r.last)}
      </ClipLink>
    </span>
    <EffectStrip runs={effect.runs} counts={r.counts} label={effectText(r.counts)} />
  </li>
)

const Fired = ({ view }: { view: AlertingView }) => {
  const now = useNow(60_000)
  const { data, isLoading, isError, error, refetch } = useAlertEffectQuery(undefined, poll(15_000))
  const rows = data ? firedRules(view, data) : []
  const runs = data?.runs.length ?? 0
  return (
    <Cell
      id="alerting-fired"
      size="fill"
      title="Rules that fired"
      meta={runs > 0 ? `in the last ${plural(runs, 'finished run')}` : undefined}
      info="What each rule says about the last finished runs, one mark for a run with the newest at the right: a filled one is flagged, an outlined one could not be judged."
      data={rows}
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : isLoading || !data ? (
        <Skeleton lines={6} />
      ) : rows.length === 0 ? (
        <GuidedEmpty
          title="Nothing fired"
          why={
            runs === 0
              ? 'No finished run is known yet.'
              : `No rule flags one of the last ${plural(runs, 'finished run')}.`
          }
          action={routeAction({ name: 'alerting', tab: 'rules' }, 'Open the rules')}
        />
      ) : (
        <ul className="al-rows al-list">
          {rows.map((r) => (
            <FiredRow key={r.id} r={r} effect={data} now={now} />
          ))}
        </ul>
      )}
    </Cell>
  )
}

type SentRowProps = { d: Delivery; run: string; now: number }

const SentRow = ({ d, run, now }: SentRowProps) => (
  <li className="al-run">
    <ToldIcon d={d} />
    <span className="al-run-name">
      <span className="al-sent-run">
        <span>
          {messageTitle(d)}
          {run ? ':' : null}
        </span>
        {run ? (
          <ClipLink
            className="goes"
            to={runHref({ repo: d.repo, id: d.run_id, attempt: d.attempt })}
            tip={run}
          >
            {run}
          </ClipLink>
        ) : null}
      </span>
      <span className="al-sub">
        To{' '}
        <RouteLink className="goes" to={openHref('sinks', d.sink)}>
          {d.sink}
        </RouteLink>
        , {messageAnswer(d)}
      </span>
    </span>
    <span className="al-run-at">
      <RelativeTime at={d.at} now={now} />
    </span>
  </li>
)

const NoMessage = ({ view }: { view: AlertingView }) => {
  const reason = useReason(view, 'sinks')
  return view.sinks.length > 0 ? (
    <GuidedEmpty
      title="No message was sent yet"
      why="A destination gets a message when a run matches one of its events, or when you send a test."
      action={routeAction({ name: 'alerting', tab: 'sinks' }, 'Open the destinations')}
    />
  ) : (
    <GuidedEmpty
      title="Nothing is sent anywhere"
      why="A destination is a place that hears what happens in a run, such as Slack."
      action={
        reason
          ? routeAction({ name: 'alerting', tab: 'sinks' }, 'Open the destinations')
          : { kind: 'link', href: newHref('sinks'), label: 'Connect Slack or another destination' }
      }
    />
  )
}

const sentText = (all: readonly Delivery[]): string | undefined => {
  if (all.length === 0) return undefined
  const failed = all.filter((d) => d.outcome !== 'sent').length
  return failed > 0 ? `${failed} of ${all.length} not delivered` : String(all.length)
}

const Sent = ({ view }: { view: AlertingView }) => {
  const now = useNow(60_000)
  const { data, isLoading, isError, error, refetch } = useRecentAlertsQuery(undefined, poll(10_000))
  const { data: effect } = useAlertEffectQuery()
  const first = useFirstLoad(isLoading, data !== undefined)
  const runs = effect?.runs ?? []
  return (
    <Cell
      id="alerting-sent"
      size="fill"
      title="Messages sent"
      meta={sentText(data?.deliveries ?? [])}
      info="The last 200 messages since this server started, with what the other side answered. A restart empties the list."
      data={data?.deliveries}
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : first || !data ? (
        <Skeleton lines={6} />
      ) : data.deliveries.length === 0 ? (
        <NoMessage view={view} />
      ) : (
        <ul className="al-rows is-sent">
          {data.deliveries.map((d, i) => (
            <SentRow key={`${d.at}-${d.sink}-${i}`} d={d} run={messageRun(d, runs)} now={now} />
          ))}
        </ul>
      )}
    </Cell>
  )
}

/** What the rules said about the last runs, beside the messages that left this server. */
export const LatelyTab = ({ view }: { view: AlertingView }) => (
  <div className="panel-frame al-lately">
    <Fired view={view} />
    <Sent view={view} />
  </div>
)
