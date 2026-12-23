import { Fragment, useState } from 'react'
import { useConfig } from '../../app/config'
import { useAppDispatch } from '../../app/hooks'
import { poll } from '../../api/api'
import { useNow } from '../../lib/now'
import { toProblem } from '../../lib/problem'
import { Badge, Banner, Button, Cell, RelativeTime } from '../../ui'
import { useSave } from '../settings/useSave'
import { refreshAlerting, useRecentAlertsQuery, useTestSinkMutation } from './api'
import { eventLabel, sinkBlurb, sinkGroups, sinkLabel, sinkRepos } from './derive'
import { Item, ReadOnly, Section } from './Item'
import { SinkForm } from './SinkForm'
import type { AlertingView, AlertSink, Delivery } from './types'
import { GuidedEmpty } from '../onboarding/empty'

const example = `sinks:
  - { type: slack, url_env: SLACK_WEBHOOK_URL, on: [failure, "finding:high"] }`

const when = (s: AlertSink): string => `Sends when ${s.on.map(eventLabel).join(' or ')}.`

const about = (s: AlertSink) => {
  const { shown, more } = sinkRepos(s)
  if (shown.length === 0) return 'every repository'
  return (
    <>
      {shown.map((repo, i) => (
        <Fragment key={repo}>
          {i === 0 ? '' : i === shown.length - 1 && more === 0 ? ' and ' : ', '}
          <span className="mono">{repo}</span>
        </Fragment>
      ))}
      {more > 0 ? ` and ${more} more` : ''}
    </>
  )
}

const where = (s: AlertSink) =>
  s.problem ? (
    <>Nothing is delivered: {s.problem}.</>
  ) : s.target ? (
    <>
      Posts to <span className="mono">{s.target}</span> about {about(s)}.
    </>
  ) : (
    <>
      Variable <span className="mono">{s.url_env}</span> is not set, so nothing is delivered.
    </>
  )

const said = (d: Delivery): string =>
  d.outcome === 'sent'
    ? `answered ${d.status} in ${d.ms} ms`
    : `${d.outcome === 'dropped' ? 'was not sent' : 'failed'}${d.error ? `: ${d.error}` : ''}`

const Lately = ({ last }: { last: Delivery | undefined }) => {
  const now = useNow(60_000)
  return last ? (
    <p className="al-last">
      <Badge tone={last.outcome === 'sent' ? 'ok' : 'danger'}>
        {last.event === 'test' ? 'Test message' : 'Last message'}
      </Badge>{' '}
      {said(last)}, <RelativeTime at={last.at} now={now} />
    </p>
  ) : null
}

const SinkItem = ({
  s,
  last,
  editable,
  onEdit,
}: {
  s: AlertSink
  last: Delivery | undefined
  editable: boolean
  onEdit: (s: AlertSink) => void
}) => {
  const [test, tested] = useTestSinkMutation()
  return (
    <Item
      id={s.id}
      title={
        s.extension ? `Extension ${s.extension}` : s.kind === 'http' ? 'HTTP request' : sinkLabel[s.kind]
      }
      summary={when(s)}
      facts={where(s)}
      state={<Badge tone={s.enabled ? 'ok' : 'warn'}>{s.enabled ? 'Active' : 'Not ready'}</Badge>}
      actions={
        <>
          <Lately last={tested.data ?? last} />
          {tested.error ? <p className="al-last tone-danger">{toProblem(tested.error).detail}</p> : null}
          {editable ? (
            <span className="al-buttons">
              <Button
                variant="ghost"
                disabled={!s.enabled || tested.isLoading}
                onClick={() => void test(s.id)}
              >
                {tested.isLoading ? 'Sending' : 'Send a test message'}
              </Button>
              {s.extension ? null : (
                <Button variant="ghost" onClick={() => onEdit(s)}>
                  Edit
                </Button>
              )}
            </span>
          ) : null}
        </>
      }
      yaml={s.extension ? undefined : s.yaml}
    />
  )
}

const OnDemand = () => {
  const { sync } = useConfig()
  return sync === 'on-demand' ? (
    <Banner tone="info" icon="info">
      This server reads GitHub only when you ask, so by itself it tells only how a run you follow ended. Start
      it with <code>mitoshi serve --sync background</code> to hear about every run; a test message works now.
    </Banner>
  ) : null
}

/** The notification sinks by kind, with the events each one sends, where it posts, what it sent last, and a test message. */
export const SinksTab = ({ view }: { view: AlertingView }) => {
  const dispatch = useAppDispatch()
  const saver = useSave()
  const [open, setOpen] = useState<AlertSink | 'new' | null>(null)
  const { data: recent } = useRecentAlertsQuery(undefined, poll(10_000))
  const groups = sinkGroups(view.sinks)
  const edit = view.edit
  const editable = edit !== undefined && !edit.sinks_reason
  const add = editable ? (
    <Button variant="secondary" icon="plus" onClick={() => setOpen('new')}>
      New sink
    </Button>
  ) : null
  return (
    <Cell
      id="alerting-sinks"
      size="fill"
      title="Sinks"
      info="A sink delivers an event of a run, such as a failure or a high finding, to a chat, an on-call tool or your own endpoint. An address is never shown in full."
      meta={`${view.sinks.length} configured`}
      actions={add}
      scroll
      data={view.sinks}
    >
      <ReadOnly reason={edit?.sinks_reason} />
      <OnDemand />
      {saver.problem ? <Banner tone="danger">{saver.problem.detail || saver.problem.title}</Banner> : null}
      {groups.length === 0 ? (
        <GuidedEmpty
          title="No sink configured"
          why="Nothing is sent out of this server. Add a sink to get a message when a run fails."
          action={
            editable
              ? { kind: 'button', label: 'Add a sink', onClick: () => setOpen('new'), primary: true }
              : { kind: 'command', code: example, label: 'sink example YAML' }
          }
        />
      ) : (
        <div className="al-sections">
          {groups.map((g) => (
            <Section key={g.kind} title={sinkLabel[g.kind]} count={g.sinks.length} blurb={sinkBlurb[g.kind]}>
              {g.sinks.map((s) => (
                <SinkItem
                  key={s.id}
                  s={s}
                  last={recent?.deliveries.find((d) => d.sink === s.id)}
                  editable={editable}
                  onEdit={setOpen}
                />
              ))}
            </Section>
          ))}
        </div>
      )}
      {open && edit ? (
        <SinkForm
          sink={open === 'new' ? undefined : open}
          edit={edit}
          taken={view.sinks.map((s) => s.id)}
          onClose={() => {
            setOpen(null)
            refreshAlerting(dispatch)
          }}
        />
      ) : null}
    </Cell>
  )
}
